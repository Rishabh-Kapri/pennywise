package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type ForecastRepository interface {
	ForecastBase(ctx context.Context, budget uuid.UUID, today string) (model.ForecastBase, error)
	// SetMinimum sets the least an account should keep. 0 removes it.
	SetMinimum(ctx context.Context, budget, account uuid.UUID, amount float64) error
}
