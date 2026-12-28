package service

import (
	"context"
	"strings"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

func payeesByName(ctx context.Context, repo repository.PayeesRepository, budgetID uuid.UUID) (map[string]uuid.UUID, error) {
	payees, err := repo.GetAll(ctx, budgetID)
	if err != nil {
		return nil, errs.Wrap(errs.CodePayeeLookupFailed, "error loading payees", err)
	}
	byName := map[string]uuid.UUID{}
	for _, p := range payees {
		key := strings.ToLower(strings.TrimSpace(p.Name))
		// Prefer an ordinary payee over a transfer payee of the same name.
		if _, exists := byName[key]; !exists || p.TransferAccountID == nil {
			byName[key] = p.ID
		}
	}
	return byName, nil
}

// statementPayee is the payee for a row: an explicit payee id, else a payee whose name matches the
// requested (or suggested) name case-insensitively, else a new payee, which
// is returned so the caller can remember it after commit.
func statementPayee(
	ctx context.Context,
	repo repository.PayeesRepository,
	budgetID uuid.UUID,
	row model.StatementRow,
	item model.StatementCreateItem,
	payeeByName map[string]uuid.UUID,
) (uuid.UUID, *model.Payee, error) {
	if item.PayeeID != nil {
		return *item.PayeeID, nil, nil
	}
	name := strings.TrimSpace(item.PayeeName)
	if name == "" {
		name = strings.TrimSpace(row.Payee)
	}
	if name == "" {
		name = row.Description
	}
	if id, ok := payeeByName[strings.ToLower(name)]; ok {
		return id, nil, nil
	}
	created, err := repo.Create(ctx, model.Payee{BudgetID: budgetID, Name: name})
	if err != nil {
		return uuid.Nil, nil, errs.Wrap(errs.CodeInternalError, "error creating payee "+name, err)
	}
	return created.ID, created, nil
}
