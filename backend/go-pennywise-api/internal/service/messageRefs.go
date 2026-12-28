package service

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// messageRefs finds the budget's account, category and payee that a message
// or a person's choice names.
type messageRefs struct {
	accounts   repository.AccountRepository
	categories repository.CategoryRepository
	payees     PayeeService
}

// account is the account a person chose for the message, else the one whose
// number ends in the digits the message names. Nil when none does.
func (s messageRefs) account(
	ctx context.Context,
	budgetID uuid.UUID,
	p model.TransactionCreatePayload,
) (*model.Account, error) {
	if p.AccountID != nil {
		account, err := s.accounts.GetById(ctx, budgetID, *p.AccountID)
		if err != nil {
			return nil, errs.Wrap(errs.CodeAccountLookupFailed, "get chosen account", err)
		}
		if account == nil || account.Deleted {
			return nil, errs.New(errs.CodeAccountLookupFailed, "the chosen account isn't in this budget")
		}
		return account, nil
	}
	suffix := utils.CleanAccountString(p.Entities.Account)
	account, err := s.accounts.GetBySuffix(ctx, budgetID, suffix)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil // an unknown account: parked for review, not retried
	}
	if err != nil {
		return nil, errs.Wrap(errs.CodeAccountLookupFailed, "find account", err)
	}
	return account, nil
}

// chosenCategory is the category a person chose, else the one the prediction
// matched, else the one it names. ok is false when that isn't a category a
// transaction can be filed under: hidden, deleted, Ready to Assign, or a name
// that more than one category has. The message then goes to Review.
func (s messageRefs) chosenCategory(
	ctx context.Context,
	budgetID uuid.UUID,
	p model.TransactionCreatePayload,
) (id uuid.UUID, ok bool, err error) {
	categories, err := s.categories.GetAllSimplified(ctx, budgetID)
	if err != nil {
		return uuid.Nil, false, errs.Wrap(errs.CodeCategoryLookupFailed, "list categories", err)
	}
	if want := cmp.Or(p.CategoryID, p.Prediction.CategoryID); want != nil {
		if !slices.ContainsFunc(categories, func(c model.CategorySimplified) bool { return c.ID == *want }) {
			return uuid.Nil, false, nil
		}
		return *want, true, nil
	}
	return categoryNamed(categories, p.Prediction.CategoryName)
}

// categoryNamed finds the one category with name: the exact spelling first,
// then ignoring case. Two with the name is no answer, not the first one.
func categoryNamed(categories []model.CategorySimplified, name string) (uuid.UUID, bool, error) {
	name = strings.TrimSpace(name)
	for _, sameCase := range []bool{true, false} {
		var found []uuid.UUID
		for _, category := range categories {
			n := strings.TrimSpace(category.Name)
			if (sameCase && n == name) || (!sameCase && strings.EqualFold(n, name)) {
				found = append(found, category.ID)
			}
		}
		if len(found) == 1 {
			return found[0], true, nil
		}
		if len(found) > 1 {
			return uuid.Nil, false, nil
		}
	}
	return uuid.Nil, false, nil
}

// payeeID finds the payee by name, or creates it.
func (s messageRefs) payeeID(ctx context.Context, name string) (uuid.UUID, error) {
	name = cmp.Or(name, "Unknown Payee")
	found, err := s.payees.Search(ctx, name)
	if err != nil {
		return uuid.Nil, errs.Wrap(errs.CodePayeeLookupFailed, "search payees", err)
	}
	for _, payee := range found {
		if strings.EqualFold(payee.Name, name) {
			return payee.ID, nil
		}
	}
	created, err := s.payees.Create(ctx, model.Payee{Name: name})
	if err != nil {
		return uuid.Nil, errs.Wrap(errs.CodePayeeCreateFailed, "create payee", err)
	}
	return created.ID, nil
}
