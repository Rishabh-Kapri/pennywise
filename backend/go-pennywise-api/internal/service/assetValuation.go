package service

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

var ErrInvalidValuation = errors.New("use a value of 0 or more and a date no later than today")

type AssetValuations struct {
	Repo  repository.AssetValuationRepository
	Audit repository.AuditedTxn
}

func (s AssetValuations) List(ctx context.Context, account uuid.UUID) ([]model.AssetValuation, error) {
	return s.Repo.Valuations(ctx, utils.MustBudgetID(ctx), account)
}

// Save sets the value on a day. A nil value removes it.
func (s AssetValuations) Save(ctx context.Context, account uuid.UUID, asOf string, value *float64) error {
	day, err := time.Parse(time.DateOnly, asOf)
	if err != nil || day.Year() < 1900 || day.After(time.Now().AddDate(0, 0, 1)) ||
		(value != nil && (*value < 0 || *value >= 1e14 || math.Round(*value*100)/100 != *value)) {
		return ErrInvalidValuation
	}
	op := operation(ctx, "SET_ASSET_VALUE")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.SaveValuation(ctx, op, account, asOf, value) })
}
