package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

func TestLockClosed(t *testing.T) {
	pool, _, s := setup(t)
	accounts := NewAccountRepository(pool)
	ctx := context.Background()
	both := []uuid.UUID{s.accountID, s.account2ID}

	closed, err := accounts.LockClosed(ctx, s.budgetID, both)
	require.NoError(t, err)
	require.Empty(t, closed)

	mustExec(t, pool, `UPDATE accounts SET closed=TRUE,name='Retired wallet' WHERE id=$1`, s.account2ID)
	closed, err = accounts.LockClosed(ctx, s.budgetID, both)
	require.NoError(t, err)
	require.Len(t, closed, 1)
	require.Equal(t, s.account2ID, closed[0].ID)
	require.Equal(t, "Retired wallet", closed[0].Name)

	closed, err = accounts.LockClosed(ctx, uuid.New(), both)
	require.NoError(t, err)
	require.Empty(t, closed, "another budget's accounts")
}

// Whichever of a payment and the account's closing starts first, a closed
// account never ends up with the payment's money.
func TestClosingRacesAPayment(t *testing.T) {
	pool, txns, s := setup(t)
	accounts, tx := NewAccountRepository(pool), NewDBTxn(pool)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	closing := model.Account{Name: "Retired wallet", Closed: true}
	closeIt := func(ctx context.Context) error {
		_, err := accounts.Update(ctx, s.budgetID, s.account2ID, closing)
		return err
	}
	// waits checks that the other side is blocked on this one's lock.
	waits := func(done <-chan error) {
		t.Helper()
		require.Eventually(t, func() bool {
			var n int
			err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'`).Scan(&n)
			return err == nil && n > 0
		}, 10*time.Second, 10*time.Millisecond)
		select {
		case err := <-done:
			t.Fatalf("didn't wait: %v", err)
		default:
		}
	}

	t.Run("the payment first: closing sees its money and refuses", func(t *testing.T) {
		done := make(chan error, 1)
		require.NoError(t, tx.Do(ctx, func(txCtx context.Context) error {
			closed, err := accounts.LockClosed(txCtx, s.budgetID, []uuid.UUID{s.account2ID})
			require.NoError(t, err)
			require.Empty(t, closed)
			go func() { done <- tx.Do(ctx, closeIt) }()
			waits(done)
			pay := newTxn(s, "2026-10-12", -100)
			pay.AccountID = &s.account2ID
			_, err = txns.Create(txCtx, pay)
			return err
		}))
		require.ErrorIs(t, <-done, repository.ErrInUse)
		mustExec(t, pool, `UPDATE transactions SET deleted=TRUE WHERE account_id=$1`, s.account2ID)
	})

	t.Run("closing first: the payment sees it closed", func(t *testing.T) {
		done := make(chan error, 1)
		var closed []model.Account
		require.NoError(t, tx.Do(ctx, func(txCtx context.Context) error {
			require.NoError(t, closeIt(txCtx))
			go func() {
				var err error
				closed, err = accounts.LockClosed(ctx, s.budgetID, []uuid.UUID{s.account2ID})
				done <- err
			}()
			waits(done)
			return nil
		}))
		require.NoError(t, <-done)
		require.Len(t, closed, 1)
	})
}

func TestPauseRecurringKeepsItsDate(t *testing.T) {
	pool, _, s := setup(t)
	rules := NewRecurringTransactionRepository(pool)
	ctx := context.Background()
	rule, err := rules.Create(ctx, s.budgetID, model.RecurringTransaction{
		Name: "Top up", AccountID: s.accountID, Amount: -100, Frequency: model.RecurringFrequencyMonthly, IntervalCount: 1, NextDate: "2026-01-15",
	})
	require.NoError(t, err)
	require.NoError(t, rules.Pause(ctx, s.budgetID, rule.ID))
	got, err := rules.GetById(ctx, s.budgetID, rule.ID)
	require.NoError(t, err)
	require.True(t, got.Paused)
	require.Equal(t, rule.NextDate, got.NextDate)
	require.ErrorIs(t, rules.Pause(ctx, uuid.New(), rule.ID), repository.ErrNotFound)
}

// A rule past its end date posts nothing more, so it can't keep an account open.
func TestFinishedRuleLetsAnAccountClose(t *testing.T) {
	pool, _, s := setup(t)
	rules, accounts := NewRecurringTransactionRepository(pool), NewAccountRepository(pool)
	ctx := context.Background()
	end := model.Date("2026-01-15")
	rule, err := rules.Create(ctx, s.budgetID, model.RecurringTransaction{
		Name: "Locker rent", AccountID: s.account2ID, Amount: -100, Frequency: model.RecurringFrequencyMonthly, IntervalCount: 1,
		NextDate: end, EndDate: &end,
	})
	require.NoError(t, err)
	closing := model.Account{Name: "Retired wallet", Closed: true}
	_, err = accounts.Update(ctx, s.budgetID, s.account2ID, closing)
	require.ErrorIs(t, err, repository.ErrInUse, "its last payment is still to come")

	moved, err := rules.MarkRun(ctx, *rule, "2026-02-15")
	require.NoError(t, err)
	require.True(t, moved)
	_, err = accounts.Update(ctx, s.budgetID, s.account2ID, closing)
	require.NoError(t, err)
}
