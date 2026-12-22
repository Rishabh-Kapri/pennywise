package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type AccountRemovalRepository interface {
	// Usage is ErrNotFound for an account that isn't the budget's, or is deleted.
	Usage(ctx context.Context, budget, account uuid.UUID) (*model.AccountUsage, error)
	// Delete runs inside op's audited transaction. ErrInUse if anything still
	// uses the account.
	Delete(ctx context.Context, op model.AuditOperation, account uuid.UUID) error
}
