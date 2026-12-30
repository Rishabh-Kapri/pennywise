package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
)

type categoryWriter struct {
	BaseRepository
}

func (r *categoryWriter) Create(ctx context.Context, category model.Category) (*model.Category, error) {
	// The group must be a live group of the same budget, or the category
	// would show (with its money) in another budget's group.
	return queryOne(ctx, r, byName[model.Category], `
		INSERT INTO categories (
			budget_id, name, category_group_id, note, is_system, hidden, deleted, created_at, updated_at
		)
		SELECT $1, $2, $3, $4, $5, FALSE, FALSE, NOW(), NOW()
		WHERE `+groupInBudget("$1", "$3")+`
		RETURNING id, name, budget_id, category_group_id, note, is_system, hidden, deleted, created_at, updated_at`,
		category.BudgetID, category.Name, category.CategoryGroupID, category.Note, category.IsSystem)
}

// DeleteById soft-deletes a category. The inflow category (Ready to Assign)
// can't be deleted: it returns [repository.ErrInUse].
func (r *categoryWriter) DeleteById(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) error {
	deleted, err := r.execChanged(ctx, `
		UPDATE categories SET deleted = TRUE, updated_at = NOW()
		WHERE id = $1 AND budget_id = $2 AND deleted = FALSE AND is_system = FALSE`,
		id, budgetId)
	if err != nil || deleted {
		return err
	}
	system, err := queryValue[bool](ctx, r,
		`SELECT is_system FROM categories WHERE id = $1 AND budget_id = $2 AND deleted = FALSE`,
		id, budgetId)
	if err == nil && system {
		return repository.ErrInUse
	}
	return notFoundError("Category")
}

func (r *categoryWriter) Update(ctx context.Context, budgetId uuid.UUID, id uuid.UUID, category model.Category) error {
	return r.execOne(ctx, notFoundError("Category or its group"), `UPDATE categories SET
		    name = $1,
				category_group_id = $2,
			  note = $3,
			  hidden = $4,
				updated_at = NOW()
		WHERE budget_id = $5 AND id = $6 AND deleted = FALSE AND `+groupInBudget("$5", "$2"),
		category.Name, category.CategoryGroupID, category.Note, category.Hidden, budgetId, id,
	)
}

// groupInBudget is a condition that holds when the category group (the
// group parameter) is NULL or a live group of the budget (budget parameter).
func groupInBudget(budget, group string) string {
	return `(` + group + `::uuid IS NULL OR EXISTS (
	SELECT 1 FROM category_groups g WHERE g.id = ` + group + `::uuid AND g.budget_id = ` + budget + ` AND g.deleted = FALSE))`
}

func (r *categoryWriter) UpdateDetails(
	ctx context.Context,
	budgetId uuid.UUID,
	id uuid.UUID,
	note *string,
	description *string,
) error {
	return r.execOne(ctx, errNoRows, `UPDATE categories SET
			note = COALESCE($1, note),
			description = COALESCE($2, description),
			updated_at = NOW()
		WHERE budget_id = $3 AND id = $4 AND deleted = FALSE`, note, description, budgetId, id)
}
