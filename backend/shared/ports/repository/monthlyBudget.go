package repository

import (
	"context"

	"github.com/google/uuid"
)

// MonthlyBudgetRepository stores what is assigned to each category per month.
// Balances aren't stored: category_balances_by_month works them out.
type MonthlyBudgetRepository interface {
	// SetBudgeted sets what is assigned to the category for month (YYYY-MM),
	// creating the row the first time. One row per category and month.
	SetBudgeted(ctx context.Context, budgetId, categoryId uuid.UUID, month string, budgeted float64) error
}
