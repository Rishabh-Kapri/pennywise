package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type AccountRepository interface {
	// GetAll's Balance and Value count entries of any date; see HeldOn.
	GetAll(ctx context.Context, budgetId uuid.UUID) ([]model.Account, error)
	// HeldOn is what each account holds at the end of a day (YYYY-MM-DD): its
	// balance, or an asset's value.
	HeldOn(ctx context.Context, budgetId uuid.UUID, day string) (map[uuid.UUID]float64, error)
	GetById(ctx context.Context, budgetId uuid.UUID, accountId uuid.UUID) (*model.Account, error)
	GetBySuffix(ctx context.Context, budgetId uuid.UUID, suffix string) (*model.Account, error)
	Search(ctx context.Context, budgetId uuid.UUID, query string) ([]model.Account, error)
	Create(ctx context.Context, account model.Account) (*model.Account, error)
	// Update changes the editable fields (name, bank, suffix, closed); the type is fixed.
	Update(ctx context.Context, budgetId uuid.UUID, id uuid.UUID, account model.Account) (*model.Account, error)
	// LockClosed returns which of these accounts are closed, by name, and keeps
	// every one of them from closing or reopening until the caller's database
	// transaction ends. Call it inside the transaction that puts money in them.
	LockClosed(ctx context.Context, budgetId uuid.UUID, accountIds []uuid.UUID) ([]model.Account, error)
	UpdateTransferPayee(ctx context.Context, accountId uuid.UUID, payeeId uuid.UUID) error
}
