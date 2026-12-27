package postgres

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type transactionRepo struct {
	BaseRepository
}

func NewTransactionRepository(pool *pgxpool.Pool) repository.TransactionRepository {
	return &transactionRepo{BaseRepository: NewBaseRepository(pool)}
}

// scannedStatus resolves transactions.status read from a database whose column
// predates the NOT NULL default (migrations/sql/00004_transactions.sql): rows imported before it
// hold NULL, which cannot be scanned into the non-pointer model field. They are
// MANUAL, the value the column default would have written. Every read of the
// column goes through a *model.TransactionStatus and this helper so a legacy row
// stays editable instead of failing its lookup.
func scannedStatus(status *model.TransactionStatus) model.TransactionStatus {
	if status == nil || *status == "" {
		return model.TransactionStatusManual
	}
	return *status
}

func (r *transactionRepo) GetAll(
	ctx context.Context,
	budgetId uuid.UUID,
	filter *model.TransactionFilter,
) ([]model.Transaction, error) {
	sql := `SELECT
			id,
			budget_id,
			date,
			payee_id,
			category_id,
			category_parts,
			account_id,
			COALESCE(note, ''),
			amount,
			status,
			raw_bank_text,
			summary,
			transfer_account_id,
			transfer_transaction_id,
			tag_ids,
			location_lat,
			location_lng,
			location_name,
			location_source,
			created_at,
			updated_at,
			version
		FROM transactions
		WHERE deleted = FALSE AND budget_id = $1`
	args := []any{budgetId}
	if filter != nil {
		argsIndex := 2 // $1 is budgetId
		if len(filter.AccountIDs) > 0 {
			sql += fmt.Sprintf(" AND account_id = ANY($%d)", argsIndex)
			args = append(args, filter.AccountIDs)
			argsIndex++
		}
		if filter.StartDate != nil {
			sql += fmt.Sprintf(" AND date >= $%d", argsIndex)
			args = append(args, *filter.StartDate)
			argsIndex++
		}
		if filter.EndDate != nil {
			sql += fmt.Sprintf(" AND date <= $%d", argsIndex)
			args = append(args, *filter.EndDate)
			argsIndex++
		}
	}
	// add the order part at last
	sql += "\nORDER BY date DESC, updated_at DESC"
	rows, err := r.Executor(ctx).Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var transactions []model.Transaction
	for rows.Next() {
		var txn model.Transaction
		var status *model.TransactionStatus
		err := rows.Scan(
			&txn.ID,
			&txn.BudgetID,
			&txn.Date,
			&txn.PayeeID,
			&txn.CategoryID,
			&txn.CategoryParts,
			&txn.AccountID,
			&txn.Note,
			&txn.Amount,
			&status,
			&txn.RawBankText,
			&txn.Summary,
			&txn.TransferAccountID,
			&txn.TransferTransactionID,
			&txn.TagIDs,
			&txn.LocationLat,
			&txn.LocationLng,
			&txn.LocationName,
			&txn.LocationSource,
			&txn.CreatedAt,
			&txn.UpdatedAt,
			&txn.Version,
		)
		if err != nil {
			return nil, err
		}
		txn.Status = scannedStatus(status)
		transactions = append(transactions, txn)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return transactions, nil
}

func (r *transactionRepo) GetById(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) (*model.Transaction, error) {
	var txn model.Transaction
	var status *model.TransactionStatus
	err := r.Executor(ctx).QueryRow(
		ctx, `
		  SELECT
		    transactions.id,
				transactions.budget_id,
				transactions.date,
				transactions.payee_id,
				transactions.category_id,
				transactions.category_parts,
				transactions.account_id,
				COALESCE(transactions.note, ''),
				transactions.amount,
				transactions.status,
		    transactions.raw_bank_text,
				transactions.summary,
				transactions.transfer_account_id,
				transactions.transfer_transaction_id,
				transactions.tag_ids,
				transactions.location_lat,
				transactions.location_lng,
				transactions.location_name,
				transactions.location_source,
				transactions.created_at,
				transactions.updated_at,
				transactions.version,
				accounts.name AS account_name,
				payees.name AS payee_name,
				categories.name AS category_name
		  FROM transactions
		  LEFT JOIN accounts    ON transactions.account_id = accounts.id
		  LEFT JOIN payees     ON transactions.payee_id = payees.id
		  LEFT JOIN categories ON transactions.category_id = categories.id
		  WHERE transactions.budget_id = $1 AND transactions.id = $2 AND transactions.deleted = FALSE
		`, budgetId, id,
	).Scan(
		&txn.ID,
		&txn.BudgetID,
		&txn.Date,
		&txn.PayeeID,
		&txn.CategoryID,
		&txn.CategoryParts,
		&txn.AccountID,
		&txn.Note,
		&txn.Amount,
		&status,
		&txn.RawBankText,
		&txn.Summary,
		&txn.TransferAccountID,
		&txn.TransferTransactionID,
		&txn.TagIDs,
		&txn.LocationLat,
		&txn.LocationLng,
		&txn.LocationName,
		&txn.LocationSource,
		&txn.CreatedAt,
		&txn.UpdatedAt,
		&txn.Version,
		&txn.AccountName,
		&txn.PayeeName,
		&txn.CategoryName,
	)
	if err != nil {
		return nil, err
	}
	txn.Status = scannedStatus(status)
	return &txn, nil
}

// Page size for GetAllNormalized: Limit 0 means defaultPageSize, and larger
// requests are capped at maxPageSize.
const (
	defaultPageSize = 30
	maxPageSize     = 100
)

func (r *transactionRepo) GetAllNormalized(
	ctx context.Context,
	budgetId uuid.UUID,
	filter *model.TransactionFilter,
) (model.PaginatedResponse[model.Transaction], error) {
	balanceExpr := "0 AS balance"

	byAccount := filter != nil && len(filter.AccountIDs) > 0
	if byAccount {
		balanceExpr = "COALESCE(running.balance,0) AS balance"
	}

	limit := defaultPageSize
	if filter != nil && filter.Limit > 0 {
		limit = int(min(filter.Limit, maxPageSize))
	}

	// sortOrder is spliced into ORDER BY, so it is reduced to one of two
	// literals here: anything but "asc" (any case) sorts newest first.
	sortOrder := "DESC"
	if filter != nil && strings.EqualFold(strings.TrimSpace(filter.SortOrder), "ASC") {
		sortOrder = "ASC"
	}

	isFirstPage := filter == nil || filter.CursorString == ""
	pointsNext := false

	var cursorDate model.Date
	var cursorUpdatedAt time.Time
	var cursorID uuid.UUID

	logger.Logger(ctx).Info("filter", "filter", filter)

	if filter != nil && filter.CursorString != "" {
		decodedCursor, err := utils.DecodeCursor(filter.CursorString)
		if err != nil {
			return model.PaginatedResponse[model.Transaction]{}, errs.Wrap(
				errs.CodeInternalError,
				"error decoding cursor",
				err,
			)
		}

		pointsNext = decodedCursor.PointsNext

		cursorDate, err = utils.CursorDateValue(decodedCursor)
		if err != nil {
			return model.PaginatedResponse[model.Transaction]{}, err
		}

		cursorUpdatedAt, err = utils.CursorTime(decodedCursor)
		if err != nil {
			return model.PaginatedResponse[model.Transaction]{}, err
		}

		cursorID, err = utils.CursorUUID(decodedCursor)
		if err != nil {
			return model.PaginatedResponse[model.Transaction]{}, err
		}
	}

	// Compute balances over the whole account before applying register filters.
	filtered := sq.
		Select(
			"transactions.id",
			"transactions.budget_id",
			"transactions.date",
			"transactions.payee_id",
			"transactions.category_id",
			"transactions.category_parts",
			"transactions.account_id",
			"COALESCE(transactions.note, '') AS note",
			"transactions.amount",
			"transactions.dedupe_hash",
			"transactions.status",
			"transactions.raw_bank_text",
			"transactions.summary",
			"transactions.transfer_account_id",
			"transactions.transfer_transaction_id",
			"transactions.tag_ids",
			"transactions.location_lat",
			"transactions.location_lng",
			"transactions.location_name",
			"transactions.location_source",
			"transactions.created_at",
			"transactions.updated_at",
			"transactions.version",
			"accounts.name AS account_name",
			"payees.name AS payee_name",
			"categories.name AS category_name",
			"CASE WHEN transactions.amount >= 0 THEN transactions.amount ELSE 0 END AS inflow",
			"CASE WHEN transactions.amount < 0 THEN ABS(transactions.amount) ELSE 0 END AS outflow",
			balanceExpr,
		).
		From("transactions").
		LeftJoin("accounts ON transactions.account_id = accounts.id").
		LeftJoin("payees ON transactions.payee_id = payees.id").
		LeftJoin("categories ON transactions.category_id = categories.id").
		Where(sq.Eq{"transactions.budget_id": budgetId}).
		Where(sq.Eq{"transactions.deleted": false})

	if byAccount {
		filtered = filtered.LeftJoin(`account_running_balances running ON running.budget_id=transactions.budget_id
			AND running.account_id=transactions.account_id AND running.id=transactions.id
			AND running.budget_id=? AND running.account_id=ANY(?)`, budgetId, filter.AccountIDs)
	}

	// The count query also sums the money in and out of every matching row, so
	// a filtered list can show its totals without loading every page, and the
	// reward points of the statement lines matched to them. A transaction has
	// at most one statement line (UNIQUE (transaction_id, kind)), so the join
	// doesn't repeat rows.
	countQuery := sq.StatementBuilder.PlaceholderFormat(sq.Dollar).
		Select(
			"COUNT(*)",
			"COALESCE(SUM(counted.amount) FILTER (WHERE transactions.amount >= 0 AND transactions.status <> 'REJECTED'), 0)::float8",
			"COALESCE(-SUM(counted.amount) FILTER (WHERE transactions.amount < 0 AND transactions.status <> 'REJECTED'), 0)::float8",
			"SUM(statement_line.rewards_points)::int",
			"COUNT(statement_line.rewards_points)",
		).
		From("transactions").
		LeftJoin("transaction_sources statement_line ON statement_line.transaction_id = transactions.id " +
			"AND statement_line.kind = 'STATEMENT_LINE'").
		Where(sq.Eq{"transactions.budget_id": budgetId}).
		Where(sq.Eq{"transactions.deleted": false})

	// Filtered by category, only that part of a split payment is counted.
	if filter != nil && len(filter.CategoryIDs) > 0 {
		countQuery = countQuery.JoinClause(`CROSS JOIN LATERAL (SELECT CASE WHEN transactions.category_parts IS NULL THEN transactions.amount
			ELSE (SELECT SUM((p->>'amount')::numeric) FROM jsonb_array_elements(transactions.category_parts) p
				WHERE (p->>'categoryId')::uuid = ANY(?)) END AS amount) counted`, filter.CategoryIDs)
	} else {
		countQuery = countQuery.JoinClause("CROSS JOIN LATERAL (SELECT transactions.amount) counted")
	}

	filtered = applyTransactionFilters(filtered, filter)
	countQuery = applyTransactionFilters(countQuery, filter)

	countSQL, countArgs, err := countQuery.ToSql()
	if err != nil {
		return model.PaginatedResponse[model.Transaction]{}, err
	}

	var total int
	var totals model.AmountTotals
	if err := r.Executor(ctx).
		QueryRow(ctx, countSQL, countArgs...).
		Scan(&total, &totals.Inflow, &totals.Outflow, &totals.RewardPoints, &totals.RewardPointsCount); err != nil {
		return model.PaginatedResponse[model.Transaction]{}, err
	}

	queryOrder := sortOrder
	if !isFirstPage && !pointsNext {
		queryOrder = utils.ReverseSortOrder(sortOrder)
	}

	// occurred_at is looked up outside filtered so it only runs for the rows
	// that survive the cursor and limit, not for every row the balance window
	// has to read.
	query := sq.StatementBuilder.PlaceholderFormat(sq.Dollar).
		Select(
			"t.*",
			`(SELECT s.occurred_at FROM transaction_sources s
			  WHERE s.transaction_id = t.id AND s.occurred_at IS NOT NULL
			  ORDER BY s.created_at, s.id LIMIT 1) AS occurred_at`,
		).
		FromSelect(filtered, "t")
	if !isFirstPage {
		query = query.Where(
			sq.Expr(
				fmt.Sprintf(
					"(t.date, t.updated_at, t.id) %s (?, ?, ?)",
					utils.CursorOperator(sortOrder, pointsNext),
				),
				cursorDate,
				cursorUpdatedAt,
				cursorID,
			),
		)
	}
	// id breaks (date, updated_at) ties, which are common: rows written in one
	// database transaction share now(). It must be the last key so the order
	// is total and matches the (date, updated_at, id) cursor comparison.
	if filter != nil && filter.LargestFirst {
		query = query.OrderBy("abs(t.amount) DESC")
	}
	query = query.OrderBy(
		"t.date "+queryOrder,
		"t.updated_at "+queryOrder,
		"t.id "+queryOrder,
	)

	query = query.Limit(uint64(limit + 1))

	sql, args, err := query.ToSql()
	if err != nil {
		return model.PaginatedResponse[model.Transaction]{}, err
	}

	rows, err := r.Executor(ctx).Query(ctx, sql, args...)
	if err != nil {
		return model.PaginatedResponse[model.Transaction]{}, err
	}
	defer rows.Close()

	var txns []model.Transaction
	for rows.Next() {
		var txn model.Transaction
		var status *model.TransactionStatus
		err := rows.Scan(
			&txn.ID,
			&txn.BudgetID,
			&txn.Date,
			&txn.PayeeID,
			&txn.CategoryID,
			&txn.CategoryParts,
			&txn.AccountID,
			&txn.Note,
			&txn.Amount,
			&txn.DedupeHash,
			&status,
			&txn.RawBankText,
			&txn.Summary,
			&txn.TransferAccountID,
			&txn.TransferTransactionID,
			&txn.TagIDs,
			&txn.LocationLat,
			&txn.LocationLng,
			&txn.LocationName,
			&txn.LocationSource,
			&txn.CreatedAt,
			&txn.UpdatedAt,
			&txn.Version,
			&txn.AccountName,
			&txn.PayeeName,
			&txn.CategoryName,
			&txn.Inflow,
			&txn.Outflow,
			&txn.Balance,
			&txn.OccurredAt,
		)
		if err != nil {
			return model.PaginatedResponse[model.Transaction]{}, err
		}
		txn.Status = scannedStatus(status)
		txns = append(txns, txn)
	}
	if err := rows.Err(); err != nil {
		return model.PaginatedResponse[model.Transaction]{}, err
	}

	hasMore := len(txns) > limit
	if hasMore {
		txns = txns[:limit]
	}
	if filter != nil && filter.LargestFirst {
		return model.PaginatedResponse[model.Transaction]{Data: txns, Total: total, Totals: &totals}, nil
	}
	if !isFirstPage && !pointsNext {
		utils.ReversePage(txns)
	}

	return model.PaginatedResponse[model.Transaction]{
		Data:       txns,
		Total:      total,
		Pagination: utils.GenerateCursorPager(txns, isFirstPage, pointsNext, hasMore, transactionCursor),
		Totals:     &totals,
	}, nil
}

func (r *transactionRepo) GetFacets(
	ctx context.Context,
	budgetId uuid.UUID,
	filter *model.TransactionFilter,
) (model.TransactionFacets, error) {
	base := model.TransactionFilter{}
	if filter != nil {
		base = *filter
	}

	withoutPayees, withoutAccounts, withoutCategories, withoutTags := base, base, base, base
	withoutPayees.PayeeIDs = nil
	withoutAccounts.AccountIDs = nil
	withoutCategories.CategoryIDs = nil
	withoutTags.TagIDs = nil

	var facets model.TransactionFacets
	var err error
	if facets.Payees, err = r.facet(ctx, budgetId, withoutPayees, "transactions", "transactions.payee_id"); err != nil {
		return model.TransactionFacets{}, err
	}
	if facets.Accounts, err = r.facet(ctx, budgetId, withoutAccounts, "transactions", "transactions.account_id"); err != nil {
		return model.TransactionFacets{}, err
	}
	if facets.Categories, err = r.facet(
		ctx, budgetId, withoutCategories,
		// A split payment counts once under each of its categories.
		`transactions CROSS JOIN LATERAL (SELECT transactions.category_id WHERE transactions.category_parts IS NULL
			UNION ALL SELECT (p->>'categoryId')::uuid FROM jsonb_array_elements(transactions.category_parts) p) AS part(category_id)`,
		"part.category_id",
	); err != nil {
		return model.TransactionFacets{}, err
	}
	// A transaction with two tags counts once under each.
	if facets.Tags, err = r.facet(
		ctx, budgetId, withoutTags,
		"transactions CROSS JOIN LATERAL unnest(transactions.tag_ids) AS tag(id)",
		"tag.id",
	); err != nil {
		return model.TransactionFacets{}, err
	}
	return facets, nil
}

// facet counts the live transactions matching filter per value of column,
// most used first. Rows where the column is NULL are left out.
func (r *transactionRepo) facet(
	ctx context.Context,
	budgetId uuid.UUID,
	filter model.TransactionFilter,
	from string,
	column string,
) ([]model.TransactionFacet, error) {
	query := sq.StatementBuilder.PlaceholderFormat(sq.Dollar).
		Select(column, "COUNT(*)").
		From(from).
		Where(sq.Eq{"transactions.budget_id": budgetId}).
		Where(sq.Eq{"transactions.deleted": false}).
		Where(sq.NotEq{column: nil})
	query = applyTransactionFilters(query, &filter).
		GroupBy(column).
		OrderBy("COUNT(*) DESC", column)

	sql, args, err := query.ToSql()
	if err != nil {
		return nil, err
	}
	rows, err := r.Executor(ctx).Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	facets, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.TransactionFacet, error) {
		var f model.TransactionFacet
		err := row.Scan(&f.ID, &f.Count)
		return f, err
	})
	if err != nil {
		return nil, err
	}
	if facets == nil {
		facets = []model.TransactionFacet{}
	}
	return facets, nil
}

func applyTransactionFilters(query sq.SelectBuilder, filter *model.TransactionFilter) sq.SelectBuilder {
	if filter == nil {
		return query
	}

	if len(filter.IDs) > 0 {
		query = query.Where(sq.Eq{"transactions.id": filter.IDs})
	}

	if len(filter.AccountIDs) > 0 {
		query = query.Where(sq.Eq{"transactions.account_id": filter.AccountIDs})
	}

	if len(filter.CategoryIDs) > 0 {
		// category_id is only the largest part of a split payment
		query = query.Where(sq.Expr(`(transactions.category_id = ANY(?) OR transactions.category_parts IS NOT NULL AND EXISTS (
			SELECT FROM jsonb_array_elements(transactions.category_parts) part WHERE (part->>'categoryId')::uuid = ANY(?)))`,
			filter.CategoryIDs, filter.CategoryIDs))
	}

	if len(filter.PayeeIDs) > 0 {
		query = query.Where(sq.Eq{"transactions.payee_id": filter.PayeeIDs})
	}

	if len(filter.TagIDs) > 0 {
		// uuid[] overlap: matches transactions carrying any of the tags
		query = query.Where(sq.Expr("transactions.tag_ids && ?", filter.TagIDs))
	}

	if filter.MinAmount != nil {
		query = query.Where("abs(transactions.amount) >= ?::numeric", *filter.MinAmount)
	}

	if filter.MaxAmount != nil {
		query = query.Where("abs(transactions.amount) <= ?::numeric", *filter.MaxAmount)
	}

	if filter.MoneyIn != nil {
		query = query.Where("(transactions.amount > 0) = ?", *filter.MoneyIn)
	}

	if filter.NoTransfers {
		query = query.Where("transactions.transfer_account_id IS NULL")
	}

	if filter.StartDate != nil {
		query = query.Where(sq.GtOrEq{"transactions.date": *filter.StartDate})
	}

	if filter.EndDate != nil {
		query = query.Where(sq.LtOrEq{"transactions.date": *filter.EndDate})
	}

	if filter.Note != nil {
		query = query.Where(sq.Expr("transactions.note ILIKE ?", "%"+*filter.Note+"%"))
	}

	if filter.Status != nil {
		query = query.Where(sq.Eq{"transactions.status": string(*filter.Status)})
	}

	return query
}

func transactionCursor(txn model.Transaction, pointsNext bool) model.Cursor {
	return model.Cursor{
		ID:         txn.ID,
		Date:       txn.Date.String(),
		UpdatedAt:  txn.UpdatedAt,
		PointsNext: pointsNext,
	}
}

// Match invalidate_account_anchor's keys and lock order across both inserts.
// Otherwise opposite transfers can each hold the lock the other needs next.
func (r *transactionRepo) LockTransferAccounts(ctx context.Context, budgetID uuid.UUID, accountIDs []uuid.UUID) error {
	_, err := r.Executor(ctx).Exec(ctx, `
		SELECT pg_advisory_xact_lock(hashtextextended('anchor:' || id::text, 0))
		FROM accounts WHERE budget_id = $1 AND id = ANY($2::uuid[])
		ORDER BY id`, budgetID, accountIDs)
	return err
}

func (r *transactionRepo) Create(ctx context.Context, txn model.Transaction) ([]model.Transaction, error) {
	var createdTxn model.Transaction
	err := r.Executor(ctx).QueryRow(
		ctx,
		`INSERT INTO transactions (
		  budget_id,
		  date,
		  payee_id,
		  category_id,
		  account_id,
		  note,
		  amount,
		  dedupe_hash,
		  status,
			raw_bank_text,
			summary,
		  transfer_account_id,
		  transfer_transaction_id,
		  tag_ids,
		  location_lat,
		  location_lng,
		  location_name,
		  location_source,
		  category_parts
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)
		RETURNING id, amount, budget_id, status, summary, version`,
		txn.BudgetID,
		txn.Date,
		txn.PayeeID,
		txn.CategoryID,
		txn.AccountID,
		txn.Note,
		txn.Amount,
		txn.DedupeHash,
		txn.Status,
		txn.RawBankText,
		txn.Summary,
		txn.TransferAccountID,
		txn.TransferTransactionID,
		txn.TagIDs,
		txn.LocationLat,
		txn.LocationLng,
		txn.LocationName,
		txn.LocationSource,
		txn.CategoryParts,
	).Scan(&createdTxn.ID, &createdTxn.Amount, &createdTxn.BudgetID, &createdTxn.Status, &createdTxn.Summary, &createdTxn.Version)
	if err != nil {
		return nil, err
	}
	txns := make([]model.Transaction, 0)
	return append(txns, createdTxn), nil
}

// CreateDeduped inserts a transaction but treats a (budget_id, dedupe_hash)
// conflict as "already created": it returns the existing row and created=false
// instead of a unique-violation error, so pipeline activity retries are
// idempotent. Transactions without a dedupe hash always insert.
func (r *transactionRepo) CreateDeduped(
	ctx context.Context,
	txn model.Transaction,
) (*model.Transaction, bool, error) {
	if txn.DedupeHash == nil || *txn.DedupeHash == "" {
		created, err := r.Create(ctx, txn)
		if err != nil {
			return nil, false, err
		}
		return &created[0], true, nil
	}

	var createdTxn model.Transaction
	err := r.Executor(ctx).QueryRow(
		ctx,
		`INSERT INTO transactions (
		  budget_id,
		  date,
		  payee_id,
		  category_id,
		  account_id,
		  note,
		  amount,
		  dedupe_hash,
		  status,
			raw_bank_text,
			summary,
		  transfer_account_id,
		  transfer_transaction_id,
		  tag_ids,
		  location_lat,
		  location_lng,
		  location_name,
		  location_source,
		  category_parts
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)
		ON CONFLICT (budget_id, dedupe_hash) WHERE dedupe_hash IS NOT NULL and deleted = FALSE
		DO NOTHING
		RETURNING id, amount, budget_id, status, summary, version`,
		txn.BudgetID,
		txn.Date,
		txn.PayeeID,
		txn.CategoryID,
		txn.AccountID,
		txn.Note,
		txn.Amount,
		txn.DedupeHash,
		txn.Status,
		txn.RawBankText,
		txn.Summary,
		txn.TransferAccountID,
		txn.TransferTransactionID,
		txn.TagIDs,
		txn.LocationLat,
		txn.LocationLng,
		txn.LocationName,
		txn.LocationSource,
		txn.CategoryParts,
	).Scan(&createdTxn.ID, &createdTxn.Amount, &createdTxn.BudgetID, &createdTxn.Status, &createdTxn.Summary, &createdTxn.Version)
	if err == nil {
		return &createdTxn, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, false, err
	}

	// Conflict: fetch the already-committed row.
	existing, err := r.FindByDedupeHash(ctx, txn.BudgetID, *txn.DedupeHash)
	if err != nil {
		return nil, false, err
	}
	if existing == nil {
		return nil, false, pgx.ErrNoRows
	}
	return existing, false, nil
}

// LockForDedupe implements [repository.TransactionRepository]. The lock is a
// transaction-level advisory lock, so it does nothing outside a transaction. It
// takes the amount's rupee and the next one up, so two amounts within a rupee
// (a bill and its rounded payment) always share a lock. Smaller first, or two
// callers could wait on each other.
func (r *transactionRepo) LockForDedupe(
	ctx context.Context,
	budgetID, accountID uuid.UUID,
	amount float64,
) error {
	rupee := int64(math.Floor(math.Round(amount*100) / 100))
	for _, n := range []int64{rupee, rupee + 1} {
		key := fmt.Sprintf("dedupe|%s|%s|%d", budgetID, accountID, n)
		if _, err := r.Executor(ctx).Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, key); err != nil {
			return err
		}
	}
	return nil
}

// LockVersion implements [repository.TransactionRepository].
func (r *transactionRepo) LockVersion(ctx context.Context, budgetId, id uuid.UUID) (int64, error) {
	// ORDER BY runs before the lock, so rows are locked in id order.
	rows, err := r.Executor(ctx).Query(ctx, `
		SELECT t.id, t.version FROM transactions t
		WHERE t.budget_id = $1 AND t.deleted = FALSE
		  AND (t.id = $2 OR t.id = (
		    SELECT transfer_transaction_id FROM transactions
		    WHERE budget_id = $1 AND id = $2 AND deleted = FALSE))
		ORDER BY t.id
		FOR UPDATE OF t`, budgetId, id)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var version int64
	found := false
	for rows.Next() {
		var rowID uuid.UUID
		var v int64
		if err := rows.Scan(&rowID, &v); err != nil {
			return 0, err
		}
		if rowID == id {
			version, found = v, true
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if !found {
		return 0, repository.ErrNotFound
	}
	return version, nil
}

// FindByDedupeHash implements [repository.TransactionRepository].
func (r *transactionRepo) FindByDedupeHash(
	ctx context.Context,
	budgetID uuid.UUID,
	hash string,
) (*model.Transaction, error) {
	var existing model.Transaction
	var existingStatus *model.TransactionStatus
	err := r.Executor(ctx).QueryRow(
		ctx,
		`SELECT id, amount, budget_id, status, summary, payee_id, category_id, category_parts, created_at, version
		 FROM transactions
		 WHERE budget_id = $1 AND dedupe_hash = $2 AND deleted = FALSE`,
		budgetID,
		hash,
	).Scan(
		&existing.ID, &existing.Amount, &existing.BudgetID, &existingStatus, &existing.Summary,
		&existing.PayeeID, &existing.CategoryID, &existing.CategoryParts, &existing.CreatedAt, &existing.Version,
	)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, repository.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	existing.Status = scannedStatus(existingStatus)
	return &existing, nil
}

func (r *transactionRepo) Update(
	ctx context.Context,
	budgetId uuid.UUID,
	id uuid.UUID,
	txn model.Transaction,
) error {
	cmdTag, err := r.Executor(ctx).Exec(
		ctx, `
		  UPDATE transactions SET
				date = $1,
				payee_id = $2,
				category_id = $3,
				account_id = $4,
				note = $5,
				amount = $6,
				transfer_account_id = $7,
				transfer_transaction_id = $8,
				tag_ids = $9,
				status = $10,
				location_lat = $11,
				location_lng = $12,
				location_name = $13,
				location_source = $14,
				category_parts = $17,
				updated_at = NOW(),
				version = version + 1
		  WHERE budget_id = $15 AND id = $16 AND deleted = FALSE
		`, txn.Date,
		txn.PayeeID,
		txn.CategoryID,
		txn.AccountID,
		txn.Note,
		txn.Amount,
		txn.TransferAccountID,
		txn.TransferTransactionID,
		txn.TagIDs,
		txn.Status,
		txn.LocationLat,
		txn.LocationLng,
		txn.LocationName,
		txn.LocationSource,
		budgetId,
		id,
		txn.CategoryParts,
	)
	if err != nil {
		return err
	}
	if cmdTag.RowsAffected() == 0 {
		return fmt.Errorf("transaction not found for id %v: %w", id, errNoRows)
	}
	return nil
}

// UpdateLocation sets or clears (all-nil) the location fields without touching
// the rest of the transaction.
func (r *transactionRepo) UpdateLocation(
	ctx context.Context,
	budgetId uuid.UUID,
	id uuid.UUID,
	lat *float64,
	lng *float64,
	name *string,
	source *model.LocationSource,
) error {
	cmdTag, err := r.Executor(ctx).Exec(
		ctx, `
			UPDATE transactions SET
				location_lat = $1,
				location_lng = $2,
				location_name = $3,
				location_source = $4,
				updated_at = NOW(),
				version = version + 1
			WHERE budget_id = $5 AND id = $6 AND deleted = FALSE
		`, lat, lng, name, source, budgetId, id,
	)
	if err != nil {
		return err
	}
	if cmdTag.RowsAffected() == 0 {
		return fmt.Errorf("transaction not found for id %v: %w", id, errNoRows)
	}
	return nil
}

// TransitionStatus implements [repository.TransactionRepository]. It leaves
// updated_at alone: it orders the running balance and the page cursor, and a
// review decision mustn't move a transaction in the list.
func (r *transactionRepo) TransitionStatus(
	ctx context.Context,
	budgetId, id uuid.UUID,
	from, to model.TransactionStatus,
) (bool, error) {
	cmdTag, err := r.Executor(ctx).Exec(ctx, `
		UPDATE transactions SET status = $1, version = version + 1
		WHERE budget_id = $2 AND id = $3 AND status = $4 AND deleted = FALSE`,
		to, budgetId, id, from,
	)
	if err != nil {
		return false, err
	}
	return cmdTag.RowsAffected() == 1, nil
}

func (r *transactionRepo) DeleteById(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) error {
	cmdTag, err := r.Executor(ctx).Exec(
		ctx, `
			UPDATE transactions
			SET deleted = TRUE, version = version + 1, updated_at = NOW()
			WHERE budget_id = $1 AND id = $2 AND deleted = FALSE
			`, budgetId, id,
	)
	if err != nil {
		return err
	}

	if cmdTag.RowsAffected() == 0 {
		return fmt.Errorf("no transaction %v in budget %v: %w", id, budgetId, errNoRows)
	}

	return nil
}
