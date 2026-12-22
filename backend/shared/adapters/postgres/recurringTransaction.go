package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type recurringTransactionRepo struct {
	BaseRepository
}

func NewRecurringTransactionRepository(pool *pgxpool.Pool) repository.RecurringTransactionRepository {
	return &recurringTransactionRepo{BaseRepository: NewBaseRepository(pool)}
}

const recurringSelect = `
	SELECT
		r.id, r.budget_id, r.name, r.account_id, r.payee_id, r.category_id,
		r.amount, COALESCE(r.note, ''), r.frequency, r.interval_count,
		r.next_date, r.end_date, r.last_run_date, r.anchor_day,
		r.mode, r.autopay, r.subscription, r.paused, r.deleted, r.created_at, r.updated_at,
		a.name, p.name, c.name
	FROM recurring_transactions r
	JOIN accounts a ON a.id = r.account_id
	LEFT JOIN payees p ON p.id = r.payee_id
	LEFT JOIN categories c ON c.id = r.category_id
`

func scanRecurring(rows pgx.Rows) (model.RecurringTransaction, error) {
	var r model.RecurringTransaction
	err := rows.Scan(
		&r.ID,
		&r.BudgetID,
		&r.Name,
		&r.AccountID,
		&r.PayeeID,
		&r.CategoryID,
		&r.Amount,
		&r.Note,
		&r.Frequency,
		&r.IntervalCount,
		&r.NextDate,
		&r.EndDate,
		&r.LastRunDate,
		&r.AnchorDay,
		&r.Mode,
		&r.Autopay,
		&r.Subscription,
		&r.Paused,
		&r.Deleted,
		&r.CreatedAt,
		&r.UpdatedAt,
		&r.AccountName,
		&r.PayeeName,
		&r.CategoryName,
	)
	return r, err
}

func (r *recurringTransactionRepo) GetAll(
	ctx context.Context,
	budgetId uuid.UUID,
) ([]model.RecurringTransaction, error) {
	rows, err := r.Executor(ctx).Query(
		ctx,
		recurringSelect+` WHERE r.budget_id = $1 AND r.deleted = FALSE ORDER BY r.next_date ASC, r.name ASC`,
		budgetId,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	results := make([]model.RecurringTransaction, 0)
	for rows.Next() {
		rule, err := scanRecurring(rows)
		if err != nil {
			return nil, err
		}
		results = append(results, rule)
	}
	return results, rows.Err()
}

func (r *recurringTransactionRepo) GetById(
	ctx context.Context,
	budgetId uuid.UUID,
	id uuid.UUID,
) (*model.RecurringTransaction, error) {
	rows, err := r.Executor(ctx).Query(
		ctx,
		recurringSelect+` WHERE r.budget_id = $1 AND r.id = $2 AND r.deleted = FALSE`,
		budgetId,
		id,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, errNoRows
	}
	rule, err := scanRecurring(rows)
	if err != nil {
		return nil, err
	}
	return &rule, nil
}

func (r *recurringTransactionRepo) GetDue(
	ctx context.Context,
	today string,
	budgetId *uuid.UUID,
	mode string,
) ([]model.RecurringTransaction, error) {
	query := recurringSelect + `
		WHERE r.deleted = FALSE AND r.paused = FALSE
			AND r.next_date <= $1 AND r.mode = $2
			AND (r.end_date IS NULL OR r.next_date <= r.end_date)`
	args := []any{today, mode}
	if budgetId != nil {
		args = append(args, *budgetId)
		query += ` AND r.budget_id = $3`
	}
	query += ` ORDER BY r.next_date ASC`

	rows, err := r.Executor(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	results := make([]model.RecurringTransaction, 0)
	for rows.Next() {
		rule, err := scanRecurring(rows)
		if err != nil {
			return nil, err
		}
		results = append(results, rule)
	}
	return results, rows.Err()
}

func (r *recurringTransactionRepo) Create(
	ctx context.Context,
	budgetId uuid.UUID,
	rule model.RecurringTransaction,
) (*model.RecurringTransaction, error) {
	var id uuid.UUID
	err := r.Executor(ctx).QueryRow(
		ctx,
		`INSERT INTO recurring_transactions (
			budget_id, name, account_id, payee_id, category_id, amount, note,
			frequency, interval_count, next_date, end_date, paused, anchor_day, mode, autopay, subscription
		)
		SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9, $10::text, $11, $12, EXTRACT(DAY FROM $10::text::date),
			COALESCE(NULLIF($13, ''), 'create'), $14, $15
		WHERE `+recurringRefsInBudget("$1", "$3", "$4", "$5")+`
		RETURNING id`,
		budgetId,
		rule.Name,
		rule.AccountID,
		rule.PayeeID,
		rule.CategoryID,
		rule.Amount,
		rule.Note,
		rule.Frequency,
		rule.IntervalCount,
		rule.NextDate,
		rule.EndDate,
		rule.Paused,
		rule.Mode,
		rule.Autopay,
		rule.Subscription,
	).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetById(ctx, budgetId, id)
}

func (r *recurringTransactionRepo) Update(
	ctx context.Context,
	budgetId uuid.UUID,
	id uuid.UUID,
	rule model.RecurringTransaction,
) error {
	cmdTag, err := r.Executor(ctx).Exec(
		ctx,
		`UPDATE recurring_transactions SET
			name = $1,
			account_id = $2,
			payee_id = $3,
			category_id = $4,
			amount = $5,
			note = $6,
			frequency = $7,
			interval_count = $8,
			next_date = $9::text,
			end_date = $10,
			paused = $11,
			-- a client that doesn't know these sends no mode
			mode = COALESCE(NULLIF($14, ''), mode),
			autopay = CASE WHEN $14 = '' THEN autopay ELSE $15 END,
			subscription = CASE WHEN $14 = '' THEN subscription ELSE $16 END,
			-- a new date from a person sets the day the rule aims for
			anchor_day = CASE WHEN next_date = $9::text THEN anchor_day ELSE EXTRACT(DAY FROM $9::text::date) END,
			updated_at = NOW()
		WHERE budget_id = $12 AND id = $13 AND deleted = FALSE
          AND (last_run_date IS NULL OR $9::text > last_run_date)
		  AND `+recurringRefsInBudget("$12", "$2", "$3", "$4"),
		rule.Name,
		rule.AccountID,
		rule.PayeeID,
		rule.CategoryID,
		rule.Amount,
		rule.Note,
		rule.Frequency,
		rule.IntervalCount,
		rule.NextDate,
		rule.EndDate,
		rule.Paused,
		budgetId,
		id,
		rule.Mode,
		rule.Autopay,
		rule.Subscription,
	)
	if err != nil {
		return err
	}
	if cmdTag.RowsAffected() == 0 {
		return errNoRows
	}
	return r.dropExpected(ctx, id, false)
}

// dropExpected removes a rule's open bills that no biller has sent. After an
// edit the next pass adds the ones still ahead again, so only those go; past
// removes the unconfirmed ones too.
func (r *recurringTransactionRepo) dropExpected(ctx context.Context, id uuid.UUID, past bool) error {
	_, err := r.Executor(ctx).Exec(ctx, `DELETE FROM bills b WHERE b.rule_id=$1 AND b.billed IS NULL AND ($2 OR b.due_date>CURRENT_DATE) AND `+openBill, id, past)
	return err
}

// MarkRun implements [repository.RecurringTransactionRepository].
func (r *recurringTransactionRepo) MarkRun(
	ctx context.Context,
	rule model.RecurringTransaction,
	nextDate model.Date,
) (bool, error) {
	cmdTag, err := r.Executor(ctx).Exec(
		ctx,
		`UPDATE recurring_transactions
		 SET next_date = $1, last_run_date = $2, updated_at = NOW()
		 WHERE id = $3 AND budget_id = $4 AND next_date = $2 AND deleted = FALSE AND paused = FALSE
         AND (end_date IS NULL OR next_date <= end_date)
         AND (last_run_date IS NULL OR last_run_date < next_date)
         AND account_id=$5 AND payee_id IS NOT DISTINCT FROM $6 AND category_id IS NOT DISTINCT FROM $7
         AND amount=$8 AND COALESCE(note,'')=$9 AND frequency=$10 AND interval_count=$11 AND anchor_day=$12`,
		nextDate, rule.NextDate, rule.ID, rule.BudgetID, rule.AccountID, rule.PayeeID, rule.CategoryID,
		rule.Amount, rule.Note, rule.Frequency, rule.IntervalCount, rule.AnchorDay,
	)
	if err != nil {
		return false, err
	}
	return cmdTag.RowsAffected() == 1, nil
}

// recurringRefsInBudget holds when the rule's account and payee are live rows
// of the budget, and its category is NULL or a live category of the budget on
// a budget account (a tracking account takes no category).
func recurringRefsInBudget(budget, account, payee, category string) string {
	return `EXISTS (SELECT 1 FROM accounts a WHERE a.id = ` + account + `::uuid AND a.budget_id = ` + budget + `
		  AND a.deleted = FALSE AND a.closed = FALSE)
		AND (` + payee + `::uuid IS NULL OR EXISTS (SELECT 1 FROM payees p WHERE p.id = ` + payee + `::uuid
		  AND p.budget_id = ` + budget + ` AND p.deleted = FALSE))
		AND (` + category + `::uuid IS NULL OR EXISTS (SELECT 1 FROM categories c
		  JOIN accounts a ON a.id = ` + account + `::uuid AND a.type IN ('checking', 'savings', 'creditCard')
		  WHERE c.id = ` + category + `::uuid AND c.budget_id = ` + budget + ` AND c.deleted = FALSE))`
}

func (r *recurringTransactionRepo) DeleteById(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) error {
	cmdTag, err := r.Executor(ctx).Exec(
		ctx,
		`UPDATE recurring_transactions SET deleted = TRUE, updated_at = NOW()
		 WHERE budget_id = $1 AND id = $2`,
		budgetId,
		id,
	)
	if err != nil {
		return err
	}
	if cmdTag.RowsAffected() == 0 {
		return errNoRows
	}
	return r.dropExpected(ctx, id, true)
}
