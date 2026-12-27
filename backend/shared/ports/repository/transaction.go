package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

// TransactionReader reads transactions.
type TransactionReader interface {
	GetAll(ctx context.Context, budgetId uuid.UUID, filter *model.TransactionFilter) ([]model.Transaction, error)
	GetById(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) (*model.Transaction, error)
	GetAllNormalized(
		ctx context.Context,
		budgetId uuid.UUID,
		filter *model.TransactionFilter,
	) (model.PaginatedResponse[model.Transaction], error)
	// GetFacets counts the payees, accounts, categories and tags of the transactions the
	// filter matches, each ignoring its own part of the filter.
	GetFacets(ctx context.Context, budgetId uuid.UUID, filter *model.TransactionFilter) (model.TransactionFacets, error)
}

// TransactionWriter changes transactions.
type TransactionWriter interface {
	Create(ctx context.Context, txn model.Transaction) ([]model.Transaction, error)
	Update(ctx context.Context, budgetId uuid.UUID, id uuid.UUID, txn model.Transaction) error
	UpdateLocation(ctx context.Context, budgetId uuid.UUID, id uuid.UUID, lat *float64, lng *float64, name *string, source *model.LocationSource) error
	// TransitionStatus moves a live transaction from status `from` to `to` and
	// reports whether it moved: false means it no longer exists or isn't in
	// `from`. Callers check model.TransactionStatus.CanMoveTo first; this only
	// makes the move safe against a concurrent one.
	TransitionStatus(ctx context.Context, budgetId, id uuid.UUID, from, to model.TransactionStatus) (bool, error)
	DeleteById(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) error
	// LockTransferAccounts takes the ledger's checkpoint locks in account ID
	// order. Call inside a transaction before writing either transfer leg.
	LockTransferAccounts(ctx context.Context, budgetID uuid.UUID, accountIDs []uuid.UUID) error
	// LockVersion returns a live transaction's version and locks the row, and
	// the other half of a transfer, until the caller's database transaction
	// ends, so neither can change between reading and writing. The two rows are
	// locked lowest id first, so requests on the two halves of one transfer
	// can't deadlock. Outside a transaction the locks are released at once.
	// ErrNotFound when there is no such live transaction.
	LockVersion(ctx context.Context, budgetId, id uuid.UUID) (int64, error)
}

// TransactionDeduper keeps one payment to one transaction.
type TransactionDeduper interface {
	CreateDeduped(ctx context.Context, txn model.Transaction) (*model.Transaction, bool, error)
	// LockForDedupe holds a lock on the account and amount (within a rupee) until the caller's
	// transaction ends, so two messages for one payment can't both create it.
	LockForDedupe(ctx context.Context, budgetID, accountID uuid.UUID, amount float64) error
	// FindByDedupeHash returns the transaction with this hash, or nil if none.
	FindByDedupeHash(ctx context.Context, budgetID uuid.UUID, hash string) (*model.Transaction, error)
}

type TransactionRepository interface {
	TransactionReader
	TransactionWriter
	TransactionDeduper
}
