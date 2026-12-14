package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type categoryGroupRepo struct {
	BaseRepository
}

func NewCategoryGroupRepository(pool *pgxpool.Pool) repository.CategoryGroupRepository {
	return &categoryGroupRepo{BaseRepository: NewBaseRepository(pool)}
}

// categoryGroupsQuery lists the budget's groups, plus a virtual "Hidden" group
// holding its hidden categories. Activity and balance come from
// category_balances_by_month, so they follow the one rule for what counts
// (migration 00040). That view has a row for every month of a category's life,
// so summing a month across a group's categories is a group total.
var categoryGroupsQuery = `
WITH bal AS MATERIALIZED (
	SELECT category_id, month, budgeted, monthly_activity, available_balance
	FROM category_balances_by_month
	WHERE budget_id = $1
),
budgeted AS MATERIALIZED (
	SELECT category_id, month, budgeted FROM monthly_budgets WHERE budget_id = $1
),
cats AS MATERIALIZED (
	SELECT
		c.id, c.category_group_id, c.hidden, c.is_system,
		json_build_object(
			-- camelCase keys to match the Category struct
			'id', c.id,
			'name', c.name,
			'budgetId', c.budget_id,
			'categoryGroupId', c.category_group_id,
			'note', c.note,
			'description', c.description,
			'goal', ` + categoryGoalJSON("c.id") + `,
			'hidden', c.hidden,
			'isSystem', c.is_system,
			'createdAt', c.created_at,
			'updatedAt', c.updated_at,
			'budgeted', COALESCE((SELECT json_object_agg(b.month, b.budgeted) FROM budgeted b WHERE b.category_id = c.id), '{}'),
			'activity', COALESCE((SELECT json_object_agg(v.month, v.monthly_activity) FROM bal v WHERE v.category_id = c.id), '{}'),
			'balance', COALESCE((SELECT json_object_agg(v.month, v.available_balance) FROM bal v WHERE v.category_id = c.id), '{}')
		)::jsonb AS category_json
	FROM categories c
	WHERE c.budget_id = $1 AND c.deleted = FALSE
),
grouped AS (
	-- which listed group each category shows under
	SELECT id, category_json,
		CASE WHEN hidden THEN '00000000-0000-0000-0000-000000000000'::uuid ELSE category_group_id END AS group_id
	FROM cats
	WHERE hidden OR NOT is_system
),
totals AS (
	SELECT g.group_id, v.month,
		SUM(v.budgeted) AS budgeted, SUM(v.monthly_activity) AS activity, SUM(v.available_balance) AS balance
	FROM grouped g JOIN bal v ON v.category_id = g.id
	GROUP BY g.group_id, v.month
),
listed AS (
	SELECT cg.id, cg.name, cg.budget_id, cg.hidden, cg.is_system, cg.created_at, cg.updated_at
	FROM category_groups cg
	WHERE cg.budget_id = $1 AND cg.deleted = FALSE
	UNION ALL
	SELECT '00000000-0000-0000-0000-000000000000'::uuid, 'Hidden', $1, TRUE, FALSE, now(), now()
)
SELECT
	l.id, l.name, l.budget_id, l.hidden, l.is_system, l.created_at, l.updated_at,
	COALESCE((SELECT json_object_agg(t.month, t.budgeted) FROM totals t WHERE t.group_id = l.id), '{}') AS budgeted,
	COALESCE((SELECT json_object_agg(t.month, t.activity) FROM totals t WHERE t.group_id = l.id), '{}') AS activity,
	COALESCE((SELECT json_object_agg(t.month, t.balance) FROM totals t WHERE t.group_id = l.id), '{}') AS balance,
	COALESCE((SELECT json_agg(g.category_json) FROM grouped g WHERE g.group_id = l.id), '[]') AS categories
FROM listed l`

func (r *categoryGroupRepo) GetAll(ctx context.Context, budgetId uuid.UUID) ([]model.CategoryGroup, error) {
	rows, err := r.Executor(ctx).Query(ctx, categoryGroupsQuery, budgetId)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var groups []model.CategoryGroup
	for rows.Next() {
		var g model.CategoryGroup
		var categoriesJSON []byte
		err := rows.Scan(
			&g.ID,
			&g.Name,
			&g.BudgetID,
			&g.Hidden,
			&g.IsSystem,
			&g.CreatedAt,
			&g.UpdatedAt,
			&g.Budgeted,
			&g.Activity,
			&g.Balance,
			&categoriesJSON,
		)
		if err != nil {
			return nil, err
		}
		if len(categoriesJSON) > 0 {
			err = json.Unmarshal(categoriesJSON, &g.Categories)
			if err != nil {
				return nil, err
			}
		} else {
			g.Categories = []model.Category{}
		}
		groups = append(groups, g)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return groups, nil
}

func (r *categoryGroupRepo) Create(ctx context.Context, categoryGroup model.CategoryGroup) (*model.CategoryGroup, error) {
	sql := `INSERT INTO category_groups (name, budget_id, hidden, is_system, deleted, created_at, updated_at)
		VALUES ($1, $2, $3, $4, FALSE, NOW(), NOW())
	  RETURNING id, name, is_system`

	var createdGroup model.CategoryGroup

	err := r.Executor(ctx).QueryRow(
		ctx,
		sql,
		categoryGroup.Name,
		categoryGroup.BudgetID,
		categoryGroup.Hidden,
		categoryGroup.IsSystem,
	).Scan(&createdGroup.ID, &createdGroup.Name, &createdGroup.IsSystem)
	if err != nil {
		return nil, err
	}
	return &createdGroup, nil
}

func (r *categoryGroupRepo) Update(ctx context.Context, budgetId uuid.UUID, id uuid.UUID, categoryGroup model.CategoryGroup) error {
	// is_system is set once, when the budget is created; clients can't change it.
	tag, err := r.Executor(ctx).Exec(
		ctx,
		`UPDATE category_groups SET name = $1, hidden = $2, updated_at = $3 WHERE id = $4 AND budget_id = $5 AND deleted = FALSE`,
		categoryGroup.Name,
		categoryGroup.Hidden,
		time.Now(),
		id,
		budgetId,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return notFoundError("Category group")
	}
	return nil
}

func (r *categoryGroupRepo) DeleteById(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) error {
	cmdTag, err := r.Executor(ctx).Exec(
		ctx,
		`UPDATE category_groups SET deleted = TRUE, updated_at = NOW()
		WHERE id = $1 AND budget_id = $2 AND deleted = FALSE AND is_system = FALSE
		  AND NOT EXISTS (SELECT 1 FROM categories c WHERE c.category_group_id = $1 AND c.deleted = FALSE)`,
		id,
		budgetId,
	)
	if err != nil {
		return err
	}
	if cmdTag.RowsAffected() == 0 {
		// A system group, or one whose categories (and their money) would be
		// left with no group to show them under.
		var exists bool
		if err := r.Executor(ctx).QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM category_groups WHERE id = $1 AND budget_id = $2 AND deleted = FALSE)`,
			id, budgetId,
		).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return repository.ErrInUse
		}
		return notFoundError("Category group")
	}
	return nil
}
