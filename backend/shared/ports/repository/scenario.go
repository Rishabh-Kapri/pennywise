package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type ScenarioRepository interface {
	Scenarios(ctx context.Context, budget uuid.UUID) ([]model.Scenario, error)
	SaveScenario(ctx context.Context, budget uuid.UUID, scenario model.Scenario, create bool) error
	DeleteScenario(ctx context.Context, budget, id uuid.UUID) error
}
