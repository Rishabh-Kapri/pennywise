package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

type checkpointStatement struct {
	repository.StatementImportRepository
	imp model.StatementImport
}

func (f *checkpointStatement) GetByID(context.Context, uuid.UUID, uuid.UUID) (*model.StatementImport, error) {
	return &f.imp, nil
}

type checkpointHistory struct{ repository.AuditRepository }

func (checkpointHistory) Checkpoint(_ context.Context, _ uuid.UUID, c *model.Checkpoint) error {
	c.Actual = -100
	return nil
}

func TestCheckpointUsesPrintedBalanceAndDate(t *testing.T) {
	id, account := uuid.New(), uuid.New()
	end, closing := "2026-11-30", 100.
	statement := &checkpointStatement{imp: model.StatementImport{Status: model.StatementImportReady, Version: 2, Sections: []model.StatementSection{{AccountID: &account, Kind: model.StatementKindCard, PeriodEnd: &end, ClosingBalance: &closing}}}}
	s := NewCheckpointService(statement, &AuditService{history: checkpointHistory{}})
	ctx := utils.WithBudgetID(context.Background(), uuid.New())
	viewer := utils.WithBudgetRole(ctx, model.BudgetRoleViewer)
	editor := utils.WithBudgetRole(ctx, model.BudgetRoleEditor)
	c, err := s.Check(viewer, id, 0, nil)
	require.NoError(t, err)
	require.False(t, c.CanVerify)
	require.Equal(t, end, c.Cutoff)
	require.Equal(t, -100., c.Expected)
	stale := int64(1)
	_, err = s.Check(viewer, id, 0, &stale)
	require.ErrorIs(t, err, ErrUndoDenied)
	_, err = s.Check(editor, id, 0, &stale)
	require.ErrorIs(t, err, repository.ErrAuditConflict)
	c, err = s.Check(editor, id, 0, nil)
	require.NoError(t, err)
	require.True(t, c.CanVerify)
	statement.imp.Sections[0].ClosingBalance = nil
	c, err = s.Check(editor, id, 0, nil)
	require.NoError(t, err)
	require.Nil(t, c)
}

func (checkpointHistory) Transfer(context.Context, uuid.UUID, uuid.UUID) (model.TransferStatus, error) {
	return model.TransferStatus{}, nil
}

func TestTransferConfirmationPermissions(t *testing.T) {
	s := AuditService{history: checkpointHistory{}}
	ctx := utils.WithBudgetID(context.Background(), uuid.New())
	viewer := utils.WithBudgetRole(ctx, model.BudgetRoleViewer)
	id := uuid.New()
	version := int64(1)
	result, err := s.Transfer(viewer, id, nil)
	require.NoError(t, err)
	require.False(t, result.CanConfirm)
	_, err = s.Transfer(viewer, id, &version)
	require.ErrorIs(t, err, ErrUndoDenied)
	result, err = s.Transfer(utils.WithBudgetRole(ctx, model.BudgetRoleEditor), id, nil)
	require.NoError(t, err)
	require.True(t, result.CanConfirm)
}

func TestCheckpointBalanceSign(t *testing.T) {
	account, end := uuid.New(), "2026-11-30"
	ctx := utils.WithBudgetID(context.Background(), uuid.New())
	for _, tt := range []struct {
		kind          string
		printed, want float64
	}{
		{model.StatementKindCard, 500, -500},
		{model.StatementKindCard, -500, 500}, // overpaid: the bank owes the user
		{model.StatementKindCard, 0, 0},
		{model.StatementKindBank, 500, 500},
		{model.StatementKindBank, -500, -500},
	} {
		statement := &checkpointStatement{imp: model.StatementImport{Status: model.StatementImportReady, Sections: []model.StatementSection{{AccountID: &account, Kind: tt.kind, PeriodEnd: &end, ClosingBalance: &tt.printed}}}}
		c, err := NewCheckpointService(statement, &AuditService{history: checkpointHistory{}}).Check(ctx, uuid.New(), 0, nil)
		require.NoError(t, err)
		require.Equal(t, tt.want, c.Expected, "%s printed %v", tt.kind, tt.printed)
	}
}
