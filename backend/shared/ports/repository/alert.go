package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type AlertRepository interface {
	// SyncAlerts makes current the budget's open alerts: new ones are added,
	// changed wording is updated and the rest are resolved. It reports whether
	// that changed any.
	SyncAlerts(ctx context.Context, budget uuid.UUID, current []model.Alert) (bool, error)
	// ClaimPushes returns the open alerts nobody was notified about and marks
	// them notified, so two instances can't both send one.
	ClaimPushes(ctx context.Context, budget uuid.UUID) ([]model.Alert, error)
	Alerts(ctx context.Context, budget, user uuid.UUID) ([]model.Alert, error)
	// ReadAlerts marks one alert read, or all of them (nil).
	ReadAlerts(ctx context.Context, budget, user uuid.UUID, id *uuid.UUID) error
	// Budgets lists the live budgets that have members.
	Budgets(ctx context.Context) ([]uuid.UUID, error)
	MailGaps(ctx context.Context, budget uuid.UUID) ([]model.MailGap, error)
}
