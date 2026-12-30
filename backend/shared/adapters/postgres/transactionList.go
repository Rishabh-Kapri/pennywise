package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

func (r *transactionReader) GetAllNormalized(
	ctx context.Context,
	budgetId uuid.UUID,
	filter *model.TransactionFilter,
) (model.PaginatedResponse[model.Transaction], error) {
	var page model.PaginatedResponse[model.Transaction] // stays empty until it succeeds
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
			return page, errs.Wrap(
				errs.CodeInternalError,
				"error decoding cursor",
				err,
			)
		}

		pointsNext = decodedCursor.PointsNext

		cursorDate, err = utils.CursorDateValue(decodedCursor)
		if err != nil {
			return page, err
		}

		cursorUpdatedAt, err = utils.CursorTime(decodedCursor)
		if err != nil {
			return page, err
		}

		cursorID, err = utils.CursorUUID(decodedCursor)
		if err != nil {
			return page, err
		}
	}

	// Compute balances over the whole account before applying register filters.
	filtered := sq.
		Select(
			transactionColumns,
			"transactions.dedupe_hash",
			transactionNameColumns,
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
		return page, err
	}

	var total int
	var totals model.AmountTotals
	if err := r.Executor(ctx).
		QueryRow(ctx, countSQL, countArgs...).
		Scan(&total, &totals.Inflow, &totals.Outflow, &totals.RewardPoints, &totals.RewardPointsCount); err != nil {
		return page, err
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
		return page, err
	}

	txns, err := queryAll(ctx, r, byName[model.Transaction], sql, args...)
	if err != nil {
		return page, err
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

	if filter.Search != nil {
		words := "%" + *filter.Search + "%"
		query = query.Where(sq.Expr(`(transactions.note ILIKE ? OR EXISTS (
			SELECT FROM payees searched WHERE searched.id = transactions.payee_id AND searched.name ILIKE ?))`, words, words))
	}

	if filter.Status != nil {
		query = query.Where(sq.Eq{"transactions.status": string(*filter.Status)})
	}

	return query
}

func transactionCursor(txn model.Transaction, pointsNext bool) model.Cursor {
	return model.Cursor{
		ID:         txn.ID,
		Date:       string(txn.Date),
		UpdatedAt:  txn.UpdatedAt,
		PointsNext: pointsNext,
	}
}

// Page size for GetAllNormalized: Limit 0 means defaultPageSize, and larger
// requests are capped at maxPageSize.
const (
	defaultPageSize = 30
	maxPageSize     = 100
)
