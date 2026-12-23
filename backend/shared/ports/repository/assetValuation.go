package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type AssetValuationRepository interface {
	// Valuations lists an asset's values, newest first.
	Valuations(ctx context.Context, budgetId, accountId uuid.UUID) ([]model.AssetValuation, error)
	// SaveValuation replaces the value on its date; a nil value removes it.
	SaveValuation(ctx context.Context, op model.AuditOperation, accountId uuid.UUID, asOf string, value *float64) error
}
