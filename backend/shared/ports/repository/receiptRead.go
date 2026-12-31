package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type ReceiptReadRepository interface {
	// AskedBy says who asked for the readings these jobs did. One that was
	// replaced by a newer reading is left out.
	AskedBy(ctx context.Context, budgetID uuid.UUID, jobIDs []uuid.UUID) (map[uuid.UUID]uuid.UUID, error)
	// Get returns the transaction's reading, or nil when it has none.
	Get(ctx context.Context, budgetID, transactionID uuid.UUID) (*model.ReceiptRead, error)
	// Library returns the readings of these transactions that the caller may see:
	// they can open every document each was read from.
	Library(ctx context.Context, budgetID uuid.UUID, transactionIDs []uuid.UUID) ([]model.ReceiptRead, error)
	// Calls lists the model calls these jobs made, oldest first.
	Calls(ctx context.Context, budgetID uuid.UUID, jobIDs []uuid.UUID) ([]model.ReadingCall, error)
	// Purchases returns how these payments are filed and what userID had read off
	// their receipts.
	Purchases(ctx context.Context, budgetID, userID uuid.UUID, transactionIDs []uuid.UUID) ([]model.PurchaseRecord, error)
	// Unread lists the payments, newest first, with receipts the caller can open
	// that were never read.
	Unread(ctx context.Context, budgetID uuid.UUID) ([]uuid.UUID, error)
	// Automatic reports whether receipts are read when attached, and whether the
	// budget's owner has a chat model at all.
	Automatic(ctx context.Context, budgetID uuid.UUID) (on, hasModel bool, err error)
	SetAutomatic(ctx context.Context, budgetID uuid.UUID, on bool) error
	// Drop forgets the reading jobID was to fill.
	Drop(ctx context.Context, budgetID, transactionID, jobID uuid.UUID) error
	// Start replaces the transaction's reading with read, for jobID to fill.
	Start(ctx context.Context, budgetID uuid.UUID, read model.ReceiptRead, jobID uuid.UUID) error
	// Finish saves what jobID read, or why it couldn't. It does nothing once
	// another job has taken over or a document was deleted.
	Finish(ctx context.Context, budgetID, transactionID, jobID uuid.UUID, receipt *model.Receipt, problem string) error
	// Place files one item of the reading, by its line from 1, where a person
	// says. ErrNotFound when that line isn't name any more.
	Place(ctx context.Context, budgetID, transactionID uuid.UUID, line int, name string, categoryID, by uuid.UUID) error
}
