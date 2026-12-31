package repository

import (
	"context"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// EmailedReceiptRepository keeps receipts that came by email until the payment
// each belongs to is known.
type EmailedReceiptRepository interface {
	// Find returns the receipt of a message, settled or not, or nil.
	Find(ctx context.Context, budgetID uuid.UUID, sourceKey string) (*model.EmailedReceipt, error)
	// Add saves a new one. False when its message has one already.
	Add(ctx context.Context, budgetID uuid.UUID, r model.EmailedReceipt) (bool, error)
	// Reread replaces what was read, unless it is settled.
	Reread(ctx context.Context, budgetID uuid.UUID, r model.EmailedReceipt) error
	// Waiting lists the ones without a payment, newest first.
	Waiting(ctx context.Context, budgetID uuid.UUID) ([]model.EmailedReceipt, error)
	// Lock returns a waiting one that nobody else can settle until the
	// transaction in ctx ends. ErrNotFound when it isn't waiting.
	Lock(ctx context.Context, budgetID, id uuid.UUID) (*model.EmailedReceipt, error)
	// Payments are the ones r may belong to: of its amount, within a rupee, from a
	// month before it to a few days after, without an emailed receipt already.
	Payments(ctx context.Context, budgetID uuid.UUID, r model.EmailedReceipt) ([]model.EmailedReceiptPayment, error)
	// Attach settles r on a payment and makes it one of its documents.
	Attach(ctx context.Context, budgetID uuid.UUID, r model.EmailedReceipt, transactionID uuid.UUID, fileName string) error
	Dismiss(ctx context.Context, budgetID, id uuid.UUID) error
	// Budgets lists the budgets with a receipt waiting.
	Budgets(ctx context.Context) ([]uuid.UUID, error)
}
