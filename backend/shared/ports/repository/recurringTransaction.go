package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type RecurringTransactionRepository interface {
	GetAll(ctx context.Context, budgetId uuid.UUID) ([]model.RecurringTransaction, error)
	GetById(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) (*model.RecurringTransaction, error)
	// GetDue returns rules of a mode ready to fire on or before today, across every
	// budget, so the background scheduler can run a single scan.
	GetDue(ctx context.Context, today string, budgetId *uuid.UUID, mode string) ([]model.RecurringTransaction, error)
	// Create and Update return ErrNotFound when the account, payee or category
	// isn't a live one of the budget, or a category is set on a tracking account.
	Create(ctx context.Context, budgetId uuid.UUID, rule model.RecurringTransaction) (*model.RecurringTransaction, error)
	Update(ctx context.Context, budgetId uuid.UUID, id uuid.UUID, rule model.RecurringTransaction) error
	// MarkRun moves a rule on from occurrence to nextDate. It reports false,
	// changing nothing, when the rule isn't at occurrence any more (another
	// run got there first) or its booking details changed meanwhile.
	MarkRun(ctx context.Context, rule model.RecurringTransaction, nextDate model.Date) (bool, error)
	// Pause stops a rule until a person resumes it. Its next date stays, so
	// nothing due is lost.
	Pause(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) error
	DeleteById(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) error
}
