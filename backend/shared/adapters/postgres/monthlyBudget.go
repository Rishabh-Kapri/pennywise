package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type monthlyBudgetRepo struct {
	BaseRepository
}

func NewMonthlyBudgetRepository(pool *pgxpool.Pool) repository.MonthlyBudgetRepository {
	return &monthlyBudgetRepo{BaseRepository: NewBaseRepository(pool)}
}

// SetBudgeted implements [repository.MonthlyBudgetRepository]. The unique
// index on (budget_id, category_id, month) makes two first writes for one
// month land on the same row.
func (r *monthlyBudgetRepo) SetBudgeted(ctx context.Context, budgetId, categoryId uuid.UUID, month string, budgeted float64) error {
	_, err := r.Executor(ctx).Exec(ctx, `
		INSERT INTO monthly_budgets (budget_id, category_id, month, budgeted, created_at, updated_at)
		VALUES ($1, $2, $3, $4, NOW(), NOW())
		ON CONFLICT (budget_id, category_id, month)
		DO UPDATE SET budgeted = EXCLUDED.budgeted, updated_at = NOW()`,
		budgetId, categoryId, month, budgeted)
	return err
}

func NewAssignmentWriter(pool *pgxpool.Pool) repository.AssignmentWriter {
	return &monthlyBudgetRepo{BaseRepository: NewBaseRepository(pool)}
}

// Adjust applies a signed amount in minor units, including a first assignment.
func (r *monthlyBudgetRepo) Adjust(ctx context.Context, budget, category uuid.UUID, month string, deltaMinor int64) error {
	tag, err := r.Executor(ctx).Exec(ctx, `
 INSERT INTO monthly_budgets (budget_id,category_id,month,budgeted)
 SELECT budget_id,id,$3,$4::bigint/100.0 FROM categories
 WHERE budget_id=$1 AND id=$2 AND NOT deleted AND NOT is_system FOR UPDATE
 ON CONFLICT (budget_id,category_id,month) DO UPDATE
 SET budgeted=monthly_budgets.budgeted+excluded.budgeted,updated_at=now()`, budget, category, month, deltaMinor)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return repository.ErrNotFound
	}
	return nil
}
