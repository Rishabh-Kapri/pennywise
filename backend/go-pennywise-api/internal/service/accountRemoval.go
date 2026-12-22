package service

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

type AccountRemoval struct {
	Repo  repository.AccountRemovalRepository
	Audit repository.AuditedTxn
}

func (s AccountRemoval) Usage(ctx context.Context, account uuid.UUID) (*model.AccountUsage, error) {
	return s.Repo.Usage(ctx, utils.MustBudgetID(ctx), account)
}

// Delete is repository.ErrInUse while anything still uses the account.
func (s AccountRemoval) Delete(ctx context.Context, account uuid.UUID) error {
	op := operation(ctx, "DELETE_ACCOUNT")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.Delete(ctx, op, account) })
}
