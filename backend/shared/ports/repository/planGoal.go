package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type PlanGoalRepository interface {
	PlanGoals(ctx context.Context, budget uuid.UUID, today string) ([]model.PlanGoal, error)
	// SavePlanGoal creates a goal or replaces its settings. ErrAuditConflict
	// when an account or category already holds another goal's money.
	SavePlanGoal(ctx context.Context, op model.AuditOperation, goal model.PlanGoal, create bool) error
	// LogTargets puts the targets someone approved into the history.
	LogTargets(ctx context.Context, op model.AuditOperation, goal model.PlanGoal, targets string) error
	DeletePlanGoal(ctx context.Context, op model.AuditOperation, id uuid.UUID) error
}
