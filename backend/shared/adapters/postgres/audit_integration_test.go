package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestAuditMove(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	s := newSeed(t, pool)
	a := NewAudit(pool)
	w := NewAssignmentWriter(pool)
	op := model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: "MOVE_MONEY", Increment: true}
	move := func(to uuid.UUID) error {
		return a.Do(ctx, op, func(ctx context.Context) error {
			if err := w.Adjust(ctx, s.budgetID, s.categoryID, "2026-12", -150001); err != nil {
				return err
			}
			return w.Adjust(ctx, s.budgetID, to, "2026-12", 150001)
		})
	}
	require.ErrorIs(t, move(uuid.New()), repository.ErrNotFound)
	var n int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM monthly_budgets WHERE budget_id=$1", s.budgetID).Scan(&n))
	require.Zero(t, n)
	require.NoError(t, move(s.category2))
	feed, err := a.History(ctx, s.budgetID, nil)
	require.NoError(t, err)
	require.Len(t, feed, 1)
	require.Len(t, feed[0].Changes, 2)
	require.JSONEq(t, `{"type":"increment","delta":1500.01,"result":1500.01}`, string(feed[0].Changes[1].Fields["budgeted"]))
	hidden, err := a.History(ctx, uuid.New(), nil)
	require.NoError(t, err)
	require.Empty(t, hidden)
	original := op.ID
	op.ID = uuid.New()
	require.NoError(t, move(s.category2))
	require.NoError(t, NewDBTxn(pool).Do(ctx, func(ctx context.Context) error {
		legs, err := a.LockMove(ctx, s.budgetID, original)
		if err != nil {
			return err
		}
		require.Len(t, legs, 2)
		undo := model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: "UNDO", Reverses: &original, Increment: true}
		return a.Do(ctx, undo, func(ctx context.Context) error {
			for _, leg := range legs {
				require.Equal(t, 2*leg.DeltaMinor, leg.CurrentMinor)
				if err := w.Adjust(ctx, s.budgetID, leg.CategoryID, leg.Month, -leg.DeltaMinor); err != nil {
					return err
				}
			}
			return nil
		})
	}))
	_, err = a.LockMove(ctx, s.budgetID, original)
	require.ErrorIs(t, err, repository.ErrAuditConflict)
	require.NoError(t, a.Do(ctx, model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: "SET_ASSIGNMENT"}, func(ctx context.Context) error {
		return NewMonthlyBudgetRepository(pool).SetBudgeted(ctx, s.budgetID, s.categoryID, "2026-12", 200)
	}))
	_, err = a.LockMove(ctx, s.budgetID, op.ID)
	require.ErrorIs(t, err, repository.ErrAuditConflict)
	_, err = pool.Exec(ctx, "DELETE FROM audit_history WHERE operation_id=$1", original)
	require.Error(t, err)
}

func TestAuditTransactionFields(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	s := newSeed(t, pool)
	a := NewAudit(pool)
	op := model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: "MERGE_PAYEES"}
	_, err := pool.Exec(ctx, `INSERT INTO transactions(budget_id,account_id,date,amount,raw_bank_text) SELECT $1,$2,'2026-12-01',-100,'private' FROM generate_series(1,2)`, s.budgetID, s.accountID)
	require.NoError(t, err)
	change := func(ctx context.Context) error {
		_, err := a.Executor(ctx).Exec(ctx, `UPDATE transactions SET payee_id=$1,version=version+1 WHERE budget_id=$2`, s.payeeID, s.budgetID)
		return err
	}
	wrong := op
	wrong.BudgetID = uuid.New()
	require.Error(t, a.Do(ctx, wrong, change))
	require.NoError(t, a.Do(ctx, op, change))
	feed, err := a.History(ctx, s.budgetID, nil)
	require.NoError(t, err)
	require.Len(t, feed, 1)
	require.Len(t, feed[0].Changes, 2)
	for _, change := range feed[0].Changes {
		require.Len(t, change.Fields, 1)
		require.Contains(t, change.Fields, "payee_id")
	}
}
