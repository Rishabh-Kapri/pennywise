package service

import (
	"context"
	"slices"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type auditFixture struct {
	repository.AuditRepository
	ops      []model.AuditOperation
	original []model.AssignmentDelta
	totals   map[uuid.UUID]int64
}

func (f *auditFixture) Do(ctx context.Context, op model.AuditOperation, fn func(context.Context) error) error {
	f.ops = append(f.ops, op)
	return fn(ctx)
}

func (f *auditFixture) Adjust(_ context.Context, _ uuid.UUID, id uuid.UUID, _ string, delta int64) error {
	f.totals[id] += delta
	return nil
}

func (f *auditFixture) LockMove(_ context.Context, _, _ uuid.UUID) ([]model.AssignmentDelta, error) {
	return slices.Clone(f.original), nil
}

func TestAuditMovePreviewAndUndo(t *testing.T) {
	user, budget, dining, groceries := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	ctx := utils.WithUserID(utils.WithBudgetID(context.Background(), budget), user)
	editor := utils.WithBudgetRole(ctx, model.BudgetRoleEditor)
	viewer := utils.WithBudgetRole(ctx, model.BudgetRoleViewer)
	f := &auditFixture{totals: map[uuid.UUID]int64{dining: 500000, groceries: 800000}}
	s := NewAuditService(fakeDBTxn{}, f, f, f)
	move := MoneyMove{From: &dining, To: &groceries, AmountMinor: 150000, Month: "2026-12"}
	_, err := s.Move(viewer, move)
	require.ErrorIs(t, err, ErrUndoDenied)
	id, err := s.Move(editor, move)
	require.NoError(t, err)
	require.Equal(t, user, *f.ops[0].UserID)
	require.Equal(t, budget, f.ops[0].BudgetID)
	require.Equal(t, int64(350000), f.totals[dining])
	require.Equal(t, int64(950000), f.totals[groceries])
	f.original = []model.AssignmentDelta{
		{CategoryID: dining, DeltaMinor: -150000, Version: 2},
		{CategoryID: groceries, DeltaMinor: 150000, Version: 2},
	}
	preview, err := s.Preview(editor, id)
	require.NoError(t, err)
	require.Equal(t, int64(150000), preview[0].DeltaMinor)
	require.Equal(t, int64(-150000), preview[1].DeltaMinor)
	f.original[1].Version++
	f.totals[groceries] += 50000
	require.ErrorIs(t, s.Undo(editor, id, map[uuid.UUID]int64{dining: 2, groceries: 2}), repository.ErrAuditConflict)
	require.Len(t, f.ops, 1)
	versions := map[uuid.UUID]int64{dining: 2, groceries: 3}
	require.ErrorIs(t, s.Undo(viewer, id, versions), ErrUndoDenied)
	require.NoError(t, s.Undo(editor, id, versions))
	require.Equal(t, id, *f.ops[1].Reverses)
	require.Equal(t, int64(500000), f.totals[dining])
	require.Equal(t, int64(850000), f.totals[groceries])
	move.From = nil
	_, err = s.Move(editor, move)
	require.NoError(t, err)
	require.Equal(t, int64(1000000), f.totals[groceries])
	require.Len(t, f.totals, 2)
	move.To = nil
	_, err = s.Move(editor, move)
	require.ErrorIs(t, err, ErrInvalidMove)
}

func (f *auditFixture) OriginalKind(context.Context, uuid.UUID, uuid.UUID) (string, error) {
	return "MOVE_MONEY", nil
}
