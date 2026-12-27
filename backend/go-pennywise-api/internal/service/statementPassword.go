package service

import (
	"context"
	"maps"
	"slices"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// StatementPasswords keeps the password that opens each account's statement PDFs.
type StatementPasswords struct {
	accounts  repository.AccountRepository
	passwords repository.StatementPasswordRepository
	// box is nil when LLM_CREDENTIALS_KEY is unset; passwords can't be saved then.
	box *utils.SecretBox
}

// Set saves the password that opens accountID's statement PDFs, sealed. An
// empty password removes it.
func (s *StatementPasswords) Set(ctx context.Context, accountID uuid.UUID, password string) error {
	budgetID := utils.MustBudgetID(ctx)
	if _, err := s.accounts.GetById(ctx, budgetID, accountID); err != nil {
		return errs.New(errs.CodeInvalidArgument, "account not found")
	}
	if s.passwords == nil {
		return errs.New(errs.CodeAdapterNotConfigured, "statement passwords need a database")
	}
	if password == "" {
		return s.passwords.Delete(ctx, budgetID, accountID)
	}
	if s.box == nil {
		return errs.New(errs.CodeAdapterNotConfigured, "saving passwords needs LLM_CREDENTIALS_KEY on the API")
	}
	sealed, err := s.box.Seal(password)
	if err != nil {
		return errs.Wrap(errs.CodeInternalError, "error sealing password", err)
	}
	return s.passwords.Set(ctx, budgetID, accountID, sealed)
}

// Accounts lists the accounts that have one saved.
func (s *StatementPasswords) Accounts(ctx context.Context) ([]uuid.UUID, error) {
	if s.passwords == nil {
		return []uuid.UUID{}, nil
	}
	sealed, err := s.passwords.ListByBudget(ctx, utils.MustBudgetID(ctx))
	if err != nil {
		return nil, err
	}
	return slices.AppendSeq([]uuid.UUID{}, maps.Keys(sealed)), nil
}
