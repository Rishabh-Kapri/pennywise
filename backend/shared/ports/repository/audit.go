package repository

import (
	"context"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

var ErrAuditConflict = errors.New("operation unavailable or changed")

var ErrUndoClosedAccount = errors.New("Reopen the closed account before undoing this change.")

type AuditedTxn interface {
	Do(context.Context, model.AuditOperation, func(context.Context) error) error
}

// AuditHistory reads the audit trail.
type AuditHistory interface {
	History(ctx context.Context, budget uuid.UUID, before *uuid.UUID) ([]model.AuditEntry, error)
	// LockMove returns the original deltas alongside the current assignments.
	LockMove(ctx context.Context, budget, operation uuid.UUID) ([]model.AssignmentDelta, error)
}

// Checkpoints compares an account with its bank balance.
type Checkpoints interface {
	Checkpoint(context.Context, uuid.UUID, *model.Checkpoint) error
	Verify(context.Context, model.AuditOperation, model.Checkpoint) error
}

// MonthlyPlans keeps what each month was first assigned.
type MonthlyPlans interface {
	Plan(context.Context, uuid.UUID, string) (model.MonthlyPlan, error)
	SavePlan(context.Context, model.AuditOperation, string, int64, bool) error
}

// TransferReview pairs and confirms the two halves of transfers.
type TransferReview interface {
	Transfer(context.Context, uuid.UUID, uuid.UUID) (model.TransferStatus, error)
	ConfirmTransfer(context.Context, model.AuditOperation, uuid.UUID, int64) error
	TransferCandidates(context.Context, uuid.UUID) ([]model.HistoricalTransfer, error)
	ResolveTransfer(context.Context, uuid.UUID, model.HistoricalTransfer, bool) error
}

// Undo finds and applies what reverses an operation.
type Undo interface {
	OriginalKind(context.Context, uuid.UUID, uuid.UUID) (string, error)
	TransactionInverse(context.Context, uuid.UUID, uuid.UUID) ([]model.UndoStep, error)
	RestoreTransactions(context.Context, uuid.UUID, []model.UndoStep) error
}

type AuditRepository interface {
	AuditHistory
	Checkpoints
	MonthlyPlans
	TransferReview
	Undo
}

type AssignmentWriter interface {
	Adjust(ctx context.Context, budget, category uuid.UUID, month string, deltaMinor int64) error
}
