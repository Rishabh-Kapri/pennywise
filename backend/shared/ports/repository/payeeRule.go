package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type PayeeRuleRepository interface {
	CreatePayeeRule(ctx context.Context, payeeMatch model.PayeeRule) error
	FindByMatchString(ctx context.Context, budgetId uuid.UUID, matchString string) (*model.PayeeRule, error)
	FindByPayeeID(ctx context.Context, budgetId uuid.UUID, payeeId uuid.UUID) ([]model.PayeeRuleDetails, error)
	GetAll(ctx context.Context, budgetId uuid.UUID) ([]model.PayeeRuleDetails, error)
	// Update is ErrNotFound when the payee has no such live rule, ErrDuplicate
	// when another live rule has the match string. Deleting a rule that is
	// already gone is fine.
	Update(ctx context.Context, budgetId uuid.UUID, id uuid.UUID, payeeRule model.PayeeRule) error
	DeleteByID(ctx context.Context, budgetId uuid.UUID, id uuid.UUID) error
}
