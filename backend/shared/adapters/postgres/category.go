package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type categoryRepo struct {
	categoryReader
	categoryWriter
}

type categoryReader struct {
	BaseRepository
}

func NewCategoryRepository(pool *pgxpool.Pool) repository.CategoryRepository {
	base := NewBaseRepository(pool)
	return &categoryRepo{categoryReader{base}, categoryWriter{base}}
}

// categoryReceipts is the money that came straight into a savings target's
// category each month. It counts toward the month like an assignment. Money back
// from the account that holds a goal isn't new, so it is left out.
const categoryReceipts = `
	SELECT t.category_id, left(t.date, 7) AS month, SUM(t.amount) AS amount
	FROM transaction_lines t
	JOIN category_goals cg ON cg.category_id = t.category_id AND cg.type IN ('MF', 'TBD')
	JOIN accounts a ON a.id = t.account_id AND NOT a.deleted AND a.type IN ` + budgetAccountTypes + `
		AND (a.budget_start_date IS NULL OR t.date >= a.budget_start_date::text)
	WHERE t.budget_id = $1 AND t.amount > 0 AND NOT t.deleted AND t.status <> 'REJECTED'
		AND NOT EXISTS (SELECT FROM plan_goal_accounts h WHERE h.account_id = t.transfer_account_id)
	GROUP BY 1, 2`

// Build both monthly maps together for all categories in the budget. Keep
// explicit assignments separate so a missing assignment differs from zero.
const categoryAmounts = `
WITH bal AS (
	SELECT category_id, month, budgeted, monthly_activity, available_balance
	FROM category_balances_by_month
	WHERE budget_id = $1
),
amounts AS (
	SELECT category_id, json_object_agg(month, monthly_activity) AS activity,
		json_object_agg(month, available_balance) AS balance
	FROM bal GROUP BY category_id
),
assignments AS (
	SELECT category_id, json_object_agg(month, budgeted) AS budgeted
	FROM monthly_budgets WHERE budget_id = $1 GROUP BY category_id
),
receipts AS (
	SELECT category_id, json_object_agg(month, amount) AS received FROM (` + categoryReceipts + `) r GROUP BY category_id
)`

// categorySelect reads a category with its per-month amounts. Append a WHERE clause.
// note is COALESCEd because the column is nullable and Category.Note is not.
var categorySelect = categoryAmounts + `
	SELECT
		categories.id,
		categories.name,
		categories.budget_id,
		categories.category_group_id,
		categories.hidden,
		COALESCE(categories.note, '') AS note,
		categories.description,
		` + categoryGoalJSON("categories.id") + ` AS goal,
		categories.is_system,
		categories.created_at,
		categories.updated_at,
		COALESCE(assignments.budgeted, '{}') AS budgeted,
		COALESCE(amounts.activity, '{}') AS activity,
		COALESCE(amounts.balance, '{}') AS balance,
		COALESCE(receipts.received, '{}') AS received
	FROM categories
	LEFT JOIN amounts ON amounts.category_id = categories.id
	LEFT JOIN assignments ON assignments.category_id = categories.id
	LEFT JOIN receipts ON receipts.category_id = categories.id
`

func (r *categoryReader) GetAll(ctx context.Context, budgetId uuid.UUID) ([]model.Category, error) {
	return queryAll(ctx, r, byName[model.Category], categorySelect+`
		WHERE categories.budget_id = $1 AND categories.deleted = FALSE`, budgetId)
}

// assignableCategories is the FROM/WHERE for the categories a transaction can
// be assigned to: not hidden, not the inflow category, not a credit-card
// payment category. It binds $1 to the budget. GetAllSimplified (what the model
// is offered) and FindClosestSimplified (what a guess is matched against) share
// it so the two can't disagree.
const assignableCategories = `FROM categories
	LEFT JOIN budgets ON categories.budget_id = budgets.id
	WHERE categories.budget_id = $1 AND
		categories.deleted = FALSE AND
		categories.hidden = FALSE AND
		categories.is_system = FALSE AND
		categories.id != (budgets.metadata ->> 'inflowCategoryId')::uuid AND
		categories.category_group_id != (budgets.metadata ->> 'ccGroupId')::uuid`

func (r *categoryReader) GetAllSimplified(ctx context.Context, budgetId uuid.UUID) ([]model.CategorySimplified, error) {
	return queryAll(ctx, r, byName[model.CategorySimplified], `
			SELECT categories.id, categories.name, categories.description
			`+assignableCategories+`
		`, budgetId)
}

// GetInflowBalance returns Ready to Assign: the inflow category's flows over
// every month (see category_flows in migration 00040). The inflow category is
// the one the budget's metadata names, not whichever is flagged is_system.
func (r *categoryReader) GetInflowBalance(ctx context.Context, budgetId uuid.UUID) (float64, error) {
	return queryValue[float64](ctx, r, `
		SELECT COALESCE(SUM(f.budgeted + f.activity), 0)::float8
		FROM category_flows f
		JOIN budgets b ON b.id = f.budget_id
		WHERE f.budget_id = $1 AND f.category_id = (b.metadata ->> 'inflowCategoryId')::uuid`, budgetId)
}

// FindClosestSimplified ranks the budget's assignable categories by trigram
// similarity to name and returns the best `limit` of them, highest score first.
// The visibility filter is deliberately identical to GetAllSimplified: the only
// categories worth matching are the ones that were offered to the model in the
// first place.
//
// Callers decide what score is good enough -- the repository ranks, it does
// not judge.
func (r *categoryReader) FindClosestSimplified(
	ctx context.Context,
	budgetId uuid.UUID,
	name string,
	limit int,
) ([]model.CategoryNameMatch, error) {
	if limit <= 0 {
		limit = 1
	}
	return queryAll(ctx, r, byName[model.CategoryNameMatch], `
			SELECT categories.id, categories.name, similarity(categories.name, $2) AS score
			`+assignableCategories+`
			ORDER BY score DESC, categories.name ASC
			LIMIT $3
		`, budgetId, name, limit)
}

func (r *categoryReader) Search(ctx context.Context, budgetId uuid.UUID, query string) ([]model.Category, error) {
	return queryAll(ctx, r, byName[model.Category], categorySelect+`
		WHERE categories.budget_id = $1 AND categories.deleted = FALSE AND categories.name LIKE $2`,
		budgetId, "%"+query+"%")
}

func (r *categoryReader) GetById(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) (*model.Category, error) {
	return queryOne(ctx, r, byName[model.Category], categorySelect+`
		WHERE categories.budget_id = $1 AND categories.deleted = FALSE AND categories.id = $2`,
		budgetId, id)
}

func (r *categoryReader) GetByIdSimplified(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) (*model.Category, error) {
	return queryOne(ctx, r, byName[model.Category], `
		  SELECT id, name, budget_id, category_group_id, hidden, COALESCE(note, '') AS note, is_system, created_at, updated_at
		  FROM categories
		  WHERE id = $1 AND budget_id = $2 AND deleted = FALSE
		`, id, budgetId)
}

func (r *categoryReader) GetDescriptionContext(
	ctx context.Context,
	budgetId uuid.UUID,
	categoryId uuid.UUID,
	payeeLimit int,
) (*model.CategoryDescriptionContext, error) {
	out, err := queryOne(ctx, r, byName[model.CategoryDescriptionContext], `
		SELECT c.name AS category_name, c.description AS current_description, COALESCE(cg.name, '') AS group_name
		FROM categories c
		LEFT JOIN category_groups cg ON cg.id = c.category_group_id
		WHERE c.budget_id = $1 AND c.id = $2 AND c.deleted = FALSE`,
		budgetId, categoryId)
	if err != nil {
		return nil, err
	}

	// A category without a group matches no sibling.
	out.SiblingCategories, err = queryList(ctx, r, pgx.RowTo[string], `
		SELECT name FROM categories
		WHERE budget_id = $1 AND id <> $2 AND deleted = FALSE AND hidden = FALSE
			AND category_group_id = (SELECT category_group_id FROM categories WHERE id = $2)
		ORDER BY name`,
		budgetId, categoryId)
	if err != nil {
		return nil, err
	}

	out.TopPayees, err = queryList(ctx, r, pgx.RowTo[string], `
		SELECT p.name
		FROM transaction_lines t
		JOIN payees p ON p.id = t.payee_id AND p.budget_id = t.budget_id
		WHERE t.budget_id = $1
		  AND t.category_id = $2
		  AND t.deleted = FALSE
		  AND p.deleted = FALSE
		  AND p.transfer_account_id IS NULL
		GROUP BY p.name
		ORDER BY COUNT(*) DESC, p.name
		LIMIT $3`,
		budgetId, categoryId, payeeLimit)
	if err != nil {
		return nil, err
	}
	return out, nil
}
