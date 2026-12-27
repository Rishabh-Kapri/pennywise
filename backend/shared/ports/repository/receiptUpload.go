package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type ReceiptUploadRepository interface {
	ReceiptUploads
	ReceiptPayments
}

type ReceiptUploads interface {
	Create(ctx context.Context, u model.ReceiptUpload) (*model.ReceiptUpload, error)
	// Get returns ErrNotFound for one the budget doesn't have.
	Get(ctx context.Context, budgetID, id uuid.UUID) (*model.ReceiptUpload, error)
	// Lock is Get that keeps others from changing it until the transaction in
	// ctx ends, so a bill can't be added twice.
	Lock(ctx context.Context, budgetID, id uuid.UUID) (*model.ReceiptUpload, error)
	// Open lists user's bills that aren't cleared or whose transaction isn't
	// deleted, newest first.
	Open(ctx context.Context, budgetID, user uuid.UUID) ([]model.ReceiptUpload, error)
	// SameFile finds a bill with this content that still has a use: waiting,
	// or on a transaction that isn't deleted. Nil when there is none.
	SameFile(ctx context.Context, budgetID uuid.UUID, hash string) (*model.ReceiptUpload, error)
	// Start clears what was read, for jobID to read again.
	Start(ctx context.Context, budgetID, id, jobID uuid.UUID) error
	// Finish saves what jobID read, or why it couldn't. It does nothing, and
	// says so, once another job has taken over or a person has settled it.
	Finish(ctx context.Context, budgetID, id, jobID uuid.UUID, receipt *model.Receipt, problem string) (bool, error)
	// Save writes the account, problem, transaction, document, matched and
	// hidden of u.
	Save(ctx context.Context, u model.ReceiptUpload) error
	Delete(ctx context.Context, budgetID, id uuid.UUID) error
	// Outcomes says what became of these bills. One that was discarded or whose file was deleted is left out.
	Outcomes(ctx context.Context, budgetID uuid.UUID, ids []uuid.UUID) ([]model.ReceiptUploadOutcome, error)
}

// ReceiptPayments finds the payments a bill may belong to.
type ReceiptPayments interface {
	// Payments lists payments from account of about amount (within a rupee,
	// without its sign) dated within days of date, the nearest amount first.
	Payments(ctx context.Context, budgetID, account uuid.UUID, amount float64, date string, days int) ([]model.ReceiptPayment, error)
	// Payment returns one transaction as Payments would, nil when it's gone.
	Payment(ctx context.Context, budgetID, transactionID uuid.UUID) (*model.ReceiptPayment, error)
}
