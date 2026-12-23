package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type EMIPlanRepository interface {
	// EMIPlans lists the budget's plans, or the one a transaction belongs to.
	EMIPlans(ctx context.Context, budget uuid.UUID, transaction *uuid.UUID, today string) ([]model.EMIPlan, error)
	// MatchInstalments links debits of exactly the instalment, one a month.
	MatchInstalments(ctx context.Context, budget uuid.UUID) error
	// SaveEMIPlan creates or changes the plan of a card purchase.
	SaveEMIPlan(ctx context.Context, op model.AuditOperation, in model.EMIPlanInput) error
	DeleteEMIPlan(ctx context.Context, op model.AuditOperation, id uuid.UUID) error
	// SetCredit confirms the conversion credit, or takes it back when nil.
	// useCategory puts it in the purchase's category, so the two cancel out.
	SetCredit(ctx context.Context, op model.AuditOperation, id uuid.UUID, credit *uuid.UUID, useCategory bool) error
	// SetInstalment links a debit on the card, or says it isn't one.
	SetInstalment(ctx context.Context, op model.AuditOperation, id, transaction uuid.UUID, linked bool) error
	// PostedEMIs are the card's plans with a confirmed credit.
	PostedEMIs(ctx context.Context, budget, account uuid.UUID) ([]model.PostedEMI, error)
}
