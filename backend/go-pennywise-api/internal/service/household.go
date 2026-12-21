package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

var ErrHouseholdInput = errors.New("invalid ownership or payer selection")

type HouseholdService struct {
	repo   repository.HouseholdRepository
	writes repository.AuditedTxn
}

func NewHouseholdService(r repository.HouseholdRepository, w repository.AuditedTxn) *HouseholdService {
	return &HouseholdService{r, w}
}

func (s *HouseholdService) Get(ctx context.Context, id *uuid.UUID) (model.Household, error) {
	h, err := s.repo.Get(ctx, utils.MustBudgetID(ctx), id)
	role := utils.BudgetRoleFromContext(ctx)
	h.CanEdit = role.CanWrite()
	h.CanManage = role == model.BudgetRoleOwner
	if !h.CanManage {
		for i := range h.People {
			h.People[i].UserID = nil
			h.People[i].Automatic = false
		}
	}
	return h, err
}

func (s *HouseholdService) AddPerson(ctx context.Context, name string) error {
	if utils.BudgetRoleFromContext(ctx) != model.BudgetRoleOwner {
		return ErrUndoDenied
	}
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return ErrHouseholdInput
	}
	op := operation(ctx, "ADD_PERSON")
	return s.writes.Do(ctx, op, func(ctx context.Context) error { return s.repo.AddPerson(ctx, op.BudgetID, name) })
}

func (s *HouseholdService) Owners(ctx context.Context, accounts []model.Ownership, confirm bool) error {
	if utils.BudgetRoleFromContext(ctx) != model.BudgetRoleOwner {
		return ErrUndoDenied
	}
	if len(accounts) == 0 {
		return ErrHouseholdInput
	}
	slices.SortFunc(accounts, func(a, b model.Ownership) int { return strings.Compare(a.AccountID.String(), b.AccountID.String()) })
	for i, a := range accounts {
		if a.AccountID == uuid.Nil || a.Version < 0 || a.Owners == nil || (a.Version == 0 && !confirm) || (i > 0 && accounts[i-1].AccountID == a.AccountID) {
			return ErrHouseholdInput
		}
	}
	op := operation(ctx, "SET_ACCOUNT_OWNERS")
	return s.writes.Do(ctx, op, func(ctx context.Context) error {
		for _, a := range accounts {
			if err := s.repo.SetOwners(ctx, op, a); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *HouseholdService) Attribute(ctx context.Context, id uuid.UUID, a model.Attribution) error {
	if !utils.BudgetRoleFromContext(ctx).CanWrite() {
		return ErrUndoDenied
	}
	if a.Version < 1 || (a.Type != "INDIVIDUAL" && a.Type != "JOINT" && a.Type != "UNKNOWN") || (a.Type == "INDIVIDUAL") != (a.PersonID != nil) {
		return ErrHouseholdInput
	}
	op := operation(ctx, "SET_ATTRIBUTION")
	return s.writes.Do(ctx, op, func(ctx context.Context) error { return s.repo.Attribute(ctx, op.BudgetID, id, a) })
}

func (s *HouseholdService) Link(ctx context.Context, user, person, previous uuid.UUID) error {
	if utils.BudgetRoleFromContext(ctx) != model.BudgetRoleOwner {
		return ErrUndoDenied
	}
	if user == uuid.Nil || person == uuid.Nil || previous == uuid.Nil || person == previous {
		return ErrHouseholdInput
	}
	op := operation(ctx, "LINK_MEMBER")
	return s.writes.Do(ctx, op, func(ctx context.Context) error { return s.repo.LinkPerson(ctx, op.BudgetID, user, person, &previous) })
}
