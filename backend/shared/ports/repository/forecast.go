package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type ForecastRepository interface {
	ForecastBase(ctx context.Context, budget uuid.UUID, today string) (model.ForecastBase, error)
	// HealthMonths covers from..to (YYYY-MM). fund and accounts are where
	// the emergency fund is kept.
	HealthMonths(ctx context.Context, budget uuid.UUID, fund, accounts []uuid.UUID, from, to string) ([]model.HealthMonth, error)
	// SetMinimum sets the least an account should keep. 0 removes it.
	SetMinimum(ctx context.Context, budget, account uuid.UUID, amount float64) error
}
