package repository

import (
	"context"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

var ErrAuditConflict = errors.New("operation unavailable or changed")

type AuditedTxn interface {
	Do(context.Context, model.AuditOperation, func(context.Context) error) error
}

type AuditRepository interface {
	Transfer(context.Context, uuid.UUID, uuid.UUID) (model.TransferStatus, error)
	ConfirmTransfer(context.Context, model.AuditOperation, uuid.UUID, int64) error
	Checkpoint(context.Context, uuid.UUID, *model.Checkpoint) error
	Verify(context.Context, model.AuditOperation, model.Checkpoint) error
	Plan(context.Context, uuid.UUID, string) (model.MonthlyPlan, error)
	SavePlan(context.Context, model.AuditOperation, string, int64, bool) error
	OriginalKind(context.Context, uuid.UUID, uuid.UUID) (string, error)
	TransactionInverse(context.Context, uuid.UUID, uuid.UUID) ([]model.UndoStep, error)
	RestoreTransactions(context.Context, uuid.UUID, []model.UndoStep) error
	History(ctx context.Context, budget uuid.UUID, before *uuid.UUID) ([]model.AuditEntry, error)
	// LockMove returns the original deltas alongside the current assignments.
	LockMove(ctx context.Context, budget, operation uuid.UUID) ([]model.AssignmentDelta, error)
}

type AssignmentWriter interface {
	Adjust(ctx context.Context, budget, category uuid.UUID, month string, deltaMinor int64) error
}
