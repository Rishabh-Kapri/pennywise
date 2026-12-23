package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type SyncStatusRepository interface {
	SyncStatus(ctx context.Context, budget, user uuid.UUID) (model.SyncStatus, error)
}
