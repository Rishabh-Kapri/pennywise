package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type categoryRepo struct {
	BaseRepository
}

func NewCategoryRepository(pool *pgxpool.Pool) repository.CategoryRepository {
	return &categoryRepo{BaseRepository: NewBaseRepository(pool)}
}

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
		COALESCE(categories.note, ''),
		categories.description,
		` + categoryGoalJSON("categories.id") + ` AS goal,
		categories.is_system,
		categories.created_at,
		categories.updated_at,
		COALESCE(assignments.budgeted, '{}') AS budgeted,
		COALESCE(amounts.activity, '{}') AS activity,
		COALESCE(amounts.balance, '{}') AS balance
	FROM categories
	LEFT JOIN amounts ON amounts.category_id = categories.id
	LEFT JOIN assignments ON assignments.category_id = categories.id
`

func scanCategory(row pgx.Row) (model.Category, error) {
	var c model.Category
	err := row.Scan(
		&c.ID, &c.Name, &c.BudgetID, &c.CategoryGroupID, &c.Hidden, &c.Note, &c.Description, &c.Goal,
		&c.IsSystem, &c.CreatedAt, &c.UpdatedAt, &c.Budgeted, &c.Activity, &c.Balance,
	)
	return c, err
}

// queryCategories runs categorySelect with where (which starts with WHERE).
func (r *categoryRepo) queryCategories(ctx context.Context, where string, args ...any) ([]model.Category, error) {
	rows, err := r.Executor(ctx).Query(ctx, categorySelect+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var categories []model.Category
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, err
		}
		categories = append(categories, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return categories, nil
}

func (r *categoryRepo) GetAll(ctx context.Context, budgetId uuid.UUID) ([]model.Category, error) {
	return r.queryCategories(ctx, `WHERE categories.budget_id = $1 AND categories.deleted = FALSE`, budgetId)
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

func (r *categoryRepo) GetAllSimplified(ctx context.Context, budgetId uuid.UUID) ([]model.CategorySimplified, error) {
	rows, err := r.Executor(ctx).Query(
		ctx, `
			SELECT categories.id, categories.name, categories.description
			`+assignableCategories+`
		`, budgetId,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var categories []model.CategorySimplified
	for rows.Next() {
		var c model.CategorySimplified
		if err := rows.Scan(&c.ID, &c.Name, &c.Description); err != nil {
			logger.Logger(ctx).Error("error scanning category", "error", err)
			return nil, err
		}
		categories = append(categories, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return categories, nil
}

// GetInflowBalance returns Ready to Assign: the inflow category's flows over
// every month (see category_flows in migration 00040). The inflow category is
// the one the budget's metadata names, not whichever is flagged is_system.
func (r *categoryRepo) GetInflowBalance(ctx context.Context, budgetId uuid.UUID) (float64, error) {
	var balance float64
	err := r.Executor(ctx).QueryRow(ctx, `
		SELECT COALESCE(SUM(f.budgeted + f.activity), 0)::float8
		FROM category_flows f
		JOIN budgets b ON b.id = f.budget_id
		WHERE f.budget_id = $1 AND f.category_id = (b.metadata ->> 'inflowCategoryId')::uuid`,
		budgetId).Scan(&balance)
	if err != nil {
		return 0, err
	}
	return balance, nil
}

// FindClosestSimplified ranks the budget's assignable categories by trigram
// similarity to name and returns the best `limit` of them, highest score first.
// The visibility filter is deliberately identical to GetAllSimplified: the only
// categories worth matching are the ones that were offered to the model in the
// first place.
//
// Callers decide what score is good enough -- the repository ranks, it does
// not judge.
func (r *categoryRepo) FindClosestSimplified(
	ctx context.Context,
	budgetId uuid.UUID,
	name string,
	limit int,
) ([]model.CategoryNameMatch, error) {
	if limit <= 0 {
		limit = 1
	}
	rows, err := r.Executor(ctx).Query(
		ctx, `
			SELECT categories.id, categories.name, similarity(categories.name, $2) AS score
			`+assignableCategories+`
			ORDER BY score DESC, categories.name ASC
			LIMIT $3
		`, budgetId, name, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var matches []model.CategoryNameMatch
	for rows.Next() {
		var m model.CategoryNameMatch
		if err := rows.Scan(&m.ID, &m.Name, &m.Score); err != nil {
			logger.Logger(ctx).Error("error scanning category match", "error", err)
			return nil, err
		}
		matches = append(matches, m)
	}
	return matches, rows.Err()
}

func (r *categoryRepo) Search(ctx context.Context, budgetId uuid.UUID, query string) ([]model.Category, error) {
	return r.queryCategories(ctx,
		`WHERE categories.budget_id = $1 AND categories.deleted = FALSE AND categories.name LIKE $2`,
		budgetId, "%"+query+"%")
}

func (r *categoryRepo) GetById(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) (*model.Category, error) {
	c, err := scanCategory(r.Executor(ctx).QueryRow(ctx,
		categorySelect+`WHERE categories.budget_id = $1 AND categories.deleted = FALSE AND categories.id = $2`,
		budgetId, id))
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *categoryRepo) GetByIdSimplified(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) (*model.Category, error) {
	var c model.Category
	err := r.Executor(ctx).QueryRow(
		ctx, `
		  SELECT id, name, budget_id, category_group_id, hidden, COALESCE(note, ''), is_system, created_at, updated_at
		  FROM categories
		  WHERE id = $1 AND budget_id = $2 AND deleted = FALSE
		`, id, budgetId,
	).Scan(&c.ID, &c.Name, &c.BudgetID, &c.CategoryGroupID, &c.Hidden, &c.Note, &c.IsSystem, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *categoryRepo) Create(ctx context.Context, category model.Category) (*model.Category, error) {
	// The group must be a live group of the same budget, or the category
	// would show (with its money) in another budget's group.
	sql := `INSERT INTO categories (
			budget_id, name, category_group_id, note, is_system, hidden, deleted, created_at, updated_at
		)
		SELECT $1, $2, $3, $4, $5, FALSE, FALSE, NOW(), NOW()
		WHERE ` + groupInBudget("$1", "$3") + `
	  RETURNING id, name, category_group_id, is_system`

	var createdCat model.Category

	err := r.Executor(ctx).QueryRow(
		ctx,
		sql,
		category.BudgetID,
		category.Name,
		category.CategoryGroupID,
		category.Note,
		category.IsSystem,
	).Scan(&createdCat.ID, &createdCat.Name, &createdCat.CategoryGroupID, &createdCat.IsSystem)
	if err != nil {
		return nil, err
	}
	return &createdCat, nil
}

// DeleteById soft-deletes a category. The inflow category (Ready to Assign)
// can't be deleted: it returns [repository.ErrInUse].
func (r *categoryRepo) DeleteById(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) error {
	cmdTag, err := r.Executor(ctx).Exec(
		ctx,
		`UPDATE categories SET
		  deleted = TRUE,
		  updated_at = NOW()
		WHERE id = $1 AND budget_id = $2 AND deleted = FALSE AND is_system = FALSE`,
		id, budgetId,
	)
	if err != nil {
		return err
	}
	if cmdTag.RowsAffected() == 0 {
		var system bool
		err := r.Executor(ctx).QueryRow(ctx,
			`SELECT is_system FROM categories WHERE id = $1 AND budget_id = $2 AND deleted = FALSE`,
			id, budgetId).Scan(&system)
		if err == nil && system {
			return repository.ErrInUse
		}
		return notFoundError("Category")
	}
	return nil
}

func (r *categoryRepo) Update(ctx context.Context, budgetId uuid.UUID, id uuid.UUID, category model.Category) error {
	tag, err := r.Executor(ctx).Exec(
		ctx,
		`UPDATE categories SET 
		    name = $1,
				category_group_id = $2,
			  note = $3,
			  hidden = $4,
				updated_at = NOW()
		WHERE budget_id = $5 AND id = $6 AND deleted = FALSE AND `+groupInBudget("$5", "$2"),
		category.Name,
		category.CategoryGroupID,
		category.Note,
		category.Hidden,
		budgetId,
		id,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return notFoundError("Category or its group")
	}
	return nil
}

// groupInBudget is a condition that holds when the category group (the
// group parameter) is NULL or a live group of the budget (budget parameter).
func groupInBudget(budget, group string) string {
	return `(` + group + `::uuid IS NULL OR EXISTS (
	SELECT 1 FROM category_groups g WHERE g.id = ` + group + `::uuid AND g.budget_id = ` + budget + ` AND g.deleted = FALSE))`
}

func (r *categoryRepo) UpdateDetails(
	ctx context.Context,
	budgetId uuid.UUID,
	id uuid.UUID,
	note *string,
	description *string,
) error {
	cmdTag, err := r.Executor(ctx).Exec(
		ctx,
		`UPDATE categories SET
			note = COALESCE($1, note),
			description = COALESCE($2, description),
			updated_at = NOW()
		WHERE budget_id = $3 AND id = $4 AND deleted = FALSE`,
		note,
		description,
		budgetId,
		id,
	)
	if err != nil {
		return err
	}
	if cmdTag.RowsAffected() == 0 {
		return errNoRows
	}
	return nil
}

func (r *categoryRepo) GetDescriptionContext(
	ctx context.Context,
	budgetId uuid.UUID,
	categoryId uuid.UUID,
	payeeLimit int,
) (*model.CategoryDescriptionContext, error) {
	db := r.Executor(ctx)
	out := model.CategoryDescriptionContext{SiblingCategories: []string{}, TopPayees: []string{}}

	var groupId *uuid.UUID
	err := db.QueryRow(
		ctx,
		`SELECT c.name, c.description, c.category_group_id, COALESCE(cg.name, '')
		FROM categories c
		LEFT JOIN category_groups cg ON cg.id = c.category_group_id
		WHERE c.budget_id = $1 AND c.id = $2 AND c.deleted = FALSE`,
		budgetId,
		categoryId,
	).Scan(&out.CategoryName, &out.CurrentDescription, &groupId, &out.GroupName)
	if err != nil {
		return nil, err
	}

	if groupId != nil {
		rows, err := db.Query(
			ctx,
			`SELECT name FROM categories
			WHERE budget_id = $1 AND category_group_id = $2 AND id <> $3
			  AND deleted = FALSE AND hidden = FALSE
			ORDER BY name`,
			budgetId,
			*groupId,
			categoryId,
		)
		if err != nil {
			return nil, err
		}
		out.SiblingCategories, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, err
		}
	}

	rows, err := db.Query(
		ctx,
		`SELECT p.name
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
		budgetId,
		categoryId,
		payeeLimit,
	)
	if err != nil {
		return nil, err
	}
	out.TopPayees, err = pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// Charit Bhatt
// 405 Philip Blvd Apt 302
// Lawrenceville, GA
// 30046
