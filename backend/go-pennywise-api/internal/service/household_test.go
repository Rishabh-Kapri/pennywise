package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type householdWrites struct {
	repository.HouseholdRepository
	operations []model.AuditOperation
}

func (f *householdWrites) Do(ctx context.Context, op model.AuditOperation, run func(context.Context) error) error {
	f.operations = append(f.operations, op)
	return run(ctx)
}

func (f *householdWrites) SetOwners(context.Context, model.AuditOperation, model.Ownership) error {
	return nil
}

func (f *householdWrites) Attribute(context.Context, uuid.UUID, uuid.UUID, model.Attribution) error {
	return nil
}

func TestHouseholdPermissionsAndConfirmation(t *testing.T) {
	f := &householdWrites{}
	s := NewHouseholdService(f, f)
	budget, user, person := uuid.New(), uuid.New(), uuid.New()
	ctx := utils.WithUserID(utils.WithBudgetID(context.Background(), budget), user)
	owner := utils.WithBudgetRole(ctx, model.BudgetRoleOwner)
	editor := utils.WithBudgetRole(ctx, model.BudgetRoleEditor)
	viewer := utils.WithBudgetRole(ctx, model.BudgetRoleViewer)
	accounts := []model.Ownership{{AccountID: uuid.New(), Owners: []uuid.UUID{person}}}
	payer := model.Attribution{Version: 1, Type: "INDIVIDUAL", PersonID: &person}
	require.ErrorIs(t, s.Link(editor, uuid.New(), person, uuid.New()), ErrUndoDenied)
	require.ErrorIs(t, s.Link(viewer, uuid.New(), person, uuid.New()), ErrUndoDenied)
	require.ErrorIs(t, s.Link(owner, uuid.New(), person, person), ErrHouseholdInput)
	require.ErrorIs(t, s.AddPerson(editor, "Partner"), ErrUndoDenied)
	require.ErrorIs(t, s.Owners(editor, accounts, true), ErrUndoDenied)
	require.ErrorIs(t, s.Owners(owner, accounts, false), ErrHouseholdInput)
	require.ErrorIs(t, s.Attribute(viewer, uuid.New(), payer), ErrUndoDenied)
	require.ErrorIs(t, s.Attribute(editor, uuid.New(), model.Attribution{Version: 1, Type: "JOINT", PersonID: &person}), ErrHouseholdInput)
	require.Empty(t, f.operations)
	require.NoError(t, s.Owners(owner, accounts, true))
	require.NoError(t, s.Attribute(editor, uuid.New(), payer))
	require.Len(t, f.operations, 2)
	require.Equal(t, user, *f.operations[1].UserID)
	require.Equal(t, budget, f.operations[1].BudgetID)
	require.NotEqual(t, person, *f.operations[1].UserID)
}
