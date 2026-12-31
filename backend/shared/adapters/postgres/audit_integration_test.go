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
	mustExec(t, pool, `INSERT INTO transactions(budget_id,account_id,date,amount,raw_bank_text) SELECT $1,$2,'2026-12-01',-100,'private' FROM generate_series(1,2)`, s.budgetID, s.accountID)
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
	require.Len(t, feed, 2)
	require.Equal(t, "DATABASE", feed[1].Source)
	require.Len(t, feed[1].Changes, 2)
	require.NotContains(t, feed[1].Changes[0].Fields, "raw_bank_text")
	require.Len(t, feed[0].Changes, 2)
	for _, change := range feed[0].Changes {
		require.Len(t, change.Fields, 1)
		require.Contains(t, change.Fields, "payee_id")
	}
}

func TestTransactionUndo(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	s := newSeed(t, pool)
	a := NewAudit(pool)
	id := uuid.New()
	change := func(kind, stmt string, args ...any) uuid.UUID {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: kind}
		require.NoError(t, a.Do(ctx, op, func(ctx context.Context) error {
			_, err := a.Executor(ctx).Exec(ctx, stmt, args...)
			return err
		}))
		return op.ID
	}
	insert := `INSERT INTO transactions(id,budget_id,account_id,date,amount) VALUES ($1,$2,$3,'2026-12-01',-250)`
	create := change("CREATE_TRANSACTION", insert, id, s.budgetID, s.accountID)
	edit := change("UPDATE_TRANSACTION", "UPDATE transactions SET amount=-300,version=version+1 WHERE id=$1", id)
	change("UPDATE_TRANSACTION", "UPDATE transactions SET note='kept',version=version+1 WHERE id=$1", id)
	require.ErrorIs(t, undo(a, s.budgetID, create), repository.ErrAuditConflict)
	require.NoError(t, undo(a, s.budgetID, edit))
	var ok bool
	require.NoError(t, pool.QueryRow(ctx, "SELECT amount=-250 AND note='kept' FROM transactions WHERE id=$1", id).Scan(&ok))
	require.True(t, ok)
	require.ErrorIs(t, undo(a, s.budgetID, edit), repository.ErrAuditConflict)
	legacy := change("UPDATE_TRANSACTION", "UPDATE transactions SET amount=-300,version=version+1 WHERE id=$1", id)
	mustExec(t, pool, "UPDATE transactions SET amount=-305 WHERE id=$1", id)
	require.ErrorIs(t, undo(a, s.budgetID, legacy), repository.ErrAuditConflict)
	second := uuid.New()
	require.NoError(t, undo(a, s.budgetID, change("CREATE_TRANSACTION", insert, second, s.budgetID, s.accountID)))
	require.NoError(t, undo(a, s.budgetID, change("DELETE_TRANSACTION", "UPDATE transactions SET deleted=true,version=version+1 WHERE id=$1", id)))
	require.NoError(t, pool.QueryRow(ctx, "SELECT NOT deleted FROM transactions WHERE id=$1", id).Scan(&ok))
	require.True(t, ok)
	change("CREATE_TRANSACTION", insert, uuid.New(), s.budgetID, s.accountID)
	require.NoError(t, undo(a, s.budgetID, change("BULK_DELETE", "UPDATE transactions SET deleted=true,version=version+1 WHERE budget_id=$1 AND NOT deleted", s.budgetID)))
	var n int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM transactions WHERE budget_id=$1 AND NOT deleted", s.budgetID).Scan(&n))
	require.Equal(t, 2, n)
}

func TestOriginalPlan(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	s := newSeed(t, pool)
	a := NewAudit(pool)
	mustExec(t, pool, "UPDATE budgets SET metadata=jsonb_build_object('inflowCategoryId',gen_random_uuid()) WHERE id=$1", s.budgetID)
	mustExec(t, pool, "INSERT INTO transactions(budget_id,account_id,date,amount) VALUES($1,$2,'2026-12-01',100)", s.budgetID, s.accountID)
	month := "2026-12"
	assign := func(v float64) model.MonthlyPlan {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: "SET_ASSIGNMENT"}
		require.NoError(t, a.Do(ctx, op, func(ctx context.Context) error {
			return NewMonthlyBudgetRepository(pool).SetBudgeted(ctx, s.budgetID, s.categoryID, month, v)
		}))
		p, err := a.Plan(ctx, s.budgetID, month)
		require.NoError(t, err)
		return p
	}
	require.Zero(t, assign(50).Revision)
	require.Equal(t, int64(1), assign(100).Revision)
	p := assign(80)
	require.Len(t, p.Lines, 1)
	require.Equal(t, 100., p.Lines[0].Original)
	require.Equal(t, 80., p.Lines[0].Current)
	save := func() error {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: "SAVE_PLAN"}
		return a.Do(ctx, op, func(ctx context.Context) error { return a.SavePlan(ctx, op, month, 1, true) })
	}
	require.NoError(t, save())
	require.ErrorIs(t, save(), repository.ErrAuditConflict)
	require.Equal(t, 80., assign(100).Lines[0].Original)
}

func TestCheckpointRechecksLedger(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	s := newSeed(t, pool)
	a := NewAudit(pool)
	c := model.Checkpoint{StatementID: uuid.New(), AccountID: s.accountID, Version: 1, Cutoff: "2026-12-31", Expected: 100}
	mustExec(t, pool, "INSERT INTO statement_imports(id,budget_id,file_name,file_hash,status) VALUES($1,$2,'test','test','ready')", c.StatementID, s.budgetID)
	verify := func() error {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: "VERIFY_BALANCE"}
		return a.Do(ctx, op, func(ctx context.Context) error { return a.Verify(ctx, op, c) })
	}
	require.ErrorIs(t, verify(), repository.ErrAuditConflict)
	mustExec(t, pool, "INSERT INTO transactions(budget_id,account_id,date,amount,status) VALUES($1,$2,'2026-12-31',100,'MANUAL'),($1,$2,'2027-01-01',-50,'MANUAL'),($1,$2,'2026-12-30',1,'REJECTED')", s.budgetID, s.accountID)
	require.NoError(t, verify())
	require.NoError(t, a.Checkpoint(ctx, s.budgetID, &c))
	require.True(t, c.Verified)
	require.Equal(t, c.Cutoff, c.Latest)
	mustExec(t, pool, "UPDATE transactions SET amount=95 WHERE budget_id=$1 AND amount=100", s.budgetID)
	require.NoError(t, a.Checkpoint(ctx, s.budgetID, &c))
	require.False(t, c.Verified)
	require.Empty(t, c.Latest)
	require.Equal(t, 95., c.Actual)

	// A corrected statement must match to the paisa, and the version read
	// before the correction can't verify it.
	mustExec(t, pool, "UPDATE statement_imports SET version=version+1 WHERE id=$1", c.StatementID)
	c.Expected = 95
	require.ErrorIs(t, verify(), repository.ErrAuditConflict)
	c.Version++
	c.Expected = 95.01
	require.ErrorIs(t, verify(), repository.ErrAuditConflict)
	c.Expected = 95
	require.NoError(t, verify())
	require.NoError(t, a.Checkpoint(ctx, s.budgetID, &c))
	require.True(t, c.Verified)
	require.Equal(t, c.Cutoff, c.Latest)
}

func TestTransferUndoGroupsLinkWritesAndRejectsChangedHalf(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	s := newSeed(t, pool)
	a := NewAudit(pool)
	op := model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: "CREATE_TRANSACTION"}
	left, right := uuid.New(), uuid.New()
	require.NoError(t, a.Do(ctx, op, func(ctx context.Context) error {
		db := a.Executor(ctx)
		_, err := db.Exec(ctx, `INSERT INTO transactions(id,budget_id,account_id,date,amount)
 VALUES($1,$3,$4,'2026-12-31',-100),($2,$3,$5,'2026-12-31',100)`, left, right, s.budgetID, s.accountID, s.account2ID)
		if err != nil {
			return err
		}
		_, err = db.Exec(ctx, `UPDATE transactions t SET transfer_transaction_id=o.id,transfer_account_id=o.account_id,version=t.version+1
 FROM transactions o WHERE t.budget_id=$1 AND o.budget_id=$1 AND t.id<>o.id`, s.budgetID)
		return err
	}))
	steps, err := a.TransactionInverse(ctx, s.budgetID, op.ID)
	require.NoError(t, err)
	require.Len(t, steps, 2)
	for _, step := range steps {
		require.JSONEq(t, "true", string(step.Patch["deleted"]))
	}
	mustExec(t, pool, "UPDATE transactions SET note='changed',version=version+1 WHERE id=$1", right)
	_, err = a.TransactionInverse(ctx, s.budgetID, op.ID)
	require.ErrorIs(t, err, repository.ErrAuditConflict)
}

func TestMoveToZeroKeepsPlanOnUndo(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	s := newSeed(t, pool)
	a := NewAudit(pool)
	w := NewAssignmentWriter(pool)
	mustExec(t, pool, "UPDATE budgets SET metadata=jsonb_build_object('inflowCategoryId',gen_random_uuid()) WHERE id=$1", s.budgetID)
	mustExec(t, pool, "INSERT INTO transactions(budget_id,account_id,date,amount) VALUES($1,$2,'2026-12-01',50)", s.budgetID, s.accountID)
	op := model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: "MOVE_MONEY", Increment: true}
	require.NoError(t, a.Do(ctx, op, func(ctx context.Context) error { return w.Adjust(ctx, s.budgetID, s.categoryID, "2026-12", 5000) }))
	require.NoError(t, NewDBTxn(pool).Do(ctx, func(ctx context.Context) error {
		legs, err := a.LockMove(ctx, s.budgetID, op.ID)
		if err != nil {
			return err
		}
		require.Len(t, legs, 1)
		return a.Do(ctx, model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: "UNDO", Increment: true, Reverses: &op.ID}, func(ctx context.Context) error {
			return w.Adjust(ctx, s.budgetID, s.categoryID, "2026-12", -legs[0].DeltaMinor)
		})
	}))
	p, err := a.Plan(ctx, s.budgetID, "2026-12")
	require.NoError(t, err)
	require.Len(t, p.Lines, 1)
	require.Equal(t, 50., p.Lines[0].Original)
	require.Zero(t, p.Lines[0].Current)
}

func TestHouseholdBalanceRelease(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	a, w := NewAudit(m.pool), NewAssignmentWriter(m.pool)
	from, to := m.categories[0], m.categories[1]
	const month = "2026-01"
	m.create(t, m.txn(m.checking, &m.inflowID, "2026-01-01", 3000))
	purchase := m.create(t, m.txn(m.checking, &from, "2026-01-05", -250))
	op := model.AuditOperation{ID: uuid.New(), BudgetID: m.budgetID, Kind: "SET_ASSIGNMENT"}
	require.NoError(t, a.Do(ctx, op, func(ctx context.Context) error {
		return m.budgets.SetBudgeted(ctx, m.budgetID, from, month, 3000)
	}))
	// Next month’s income arrives after January has been fully assigned.
	m.create(t, m.txn(m.checking, &m.inflowID, "2026-02-01", 100))
	check := func(dining, groceries float64) {
		t.Helper()
		var d, g, rta float64
		require.NoError(t, m.pool.QueryRow(ctx, `SELECT
 coalesce(sum(available_balance) filter(where category_id=$2),0),
 coalesce(sum(available_balance) filter(where category_id=$3),0),
 sum(available_balance) filter(where category_id=$4)
 FROM category_balances_by_month WHERE budget_id=$1 AND month='2026-02'`, m.budgetID, from, to, m.inflowID).Scan(&d, &g, &rta))
		require.Equal(t, []float64{dining, groceries, 100}, []float64{d, g, rta})
		plan, err := a.Plan(ctx, m.budgetID, month)
		require.NoError(t, err)
		require.Equal(t, int64(1), plan.Revision)
		var original, current float64
		for _, line := range plan.Lines {
			original += line.Original
			current += line.Current
		}
		require.Equal(t, 3000., original)
		require.Equal(t, 3000., current)
		m.checkIdentities(t, "household release")
	}
	check(2750, 0)
	move := model.AuditOperation{ID: uuid.New(), BudgetID: m.budgetID, Kind: "MOVE_MONEY", Increment: true}
	run := func(dest uuid.UUID) error {
		return a.Do(ctx, move, func(ctx context.Context) error {
			if err := w.Adjust(ctx, m.budgetID, from, month, -150000); err != nil {
				return err
			}
			return w.Adjust(ctx, m.budgetID, dest, month, 150000)
		})
	}
	require.ErrorIs(t, run(uuid.New()), repository.ErrNotFound)
	check(2750, 0)
	require.NoError(t, run(to))
	check(1250, 1500)
	undo := model.AuditOperation{ID: uuid.New(), BudgetID: m.budgetID, Kind: "UNDO", Reverses: &move.ID, Increment: true}
	require.NoError(t, NewDBTxn(m.pool).Do(ctx, func(ctx context.Context) error {
		legs, err := a.LockMove(ctx, m.budgetID, move.ID)
		if err != nil {
			return err
		}
		return a.Do(ctx, undo, func(ctx context.Context) error {
			for _, leg := range legs {
				if err := w.Adjust(ctx, m.budgetID, leg.CategoryID, leg.Month, -leg.DeltaMinor); err != nil {
					return err
				}
			}
			return nil
		})
	}))
	check(2750, 0)
	c := model.Checkpoint{StatementID: uuid.New(), AccountID: m.checking, Version: 1, Cutoff: "2026-01-31", Expected: 2750}
	mustExec(t, m.pool, "INSERT INTO statement_imports(id,budget_id,file_name,file_hash,status) VALUES($1,$2,'test','test','ready')", c.StatementID, m.budgetID)
	verify := model.AuditOperation{ID: uuid.New(), BudgetID: m.budgetID, Kind: "VERIFY_BALANCE"}
	require.NoError(t, a.Do(ctx, verify, func(ctx context.Context) error { return a.Verify(ctx, verify, c) }))
	mustExec(t, m.pool, "UPDATE transactions SET category_id=$1 WHERE id=$2", to, purchase.ID)
	check(3000, -250)
	require.NoError(t, a.Checkpoint(ctx, m.budgetID, &c))
	require.True(t, c.Verified)
}

func TestUndoClosedAccount(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	s := newSeed(t, pool)
	a := NewAudit(pool)
	id := uuid.New()
	mustExec(t, pool, "INSERT INTO transactions(id,budget_id,account_id,date,amount,status) VALUES ($1,$2,$3,'2026-12-01',-700,'MANUAL')", id, s.budgetID, s.accountID)
	change := func(kind, stmt string, args ...any) uuid.UUID {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: kind}
		require.NoError(t, a.Do(ctx, op, func(ctx context.Context) error {
			_, err := a.Executor(ctx).Exec(ctx, stmt, append([]any{id}, args...)...)
			return err
		}))
		return op.ID
	}
	remove := change("DELETE_TRANSACTION", "UPDATE transactions SET deleted=true,version=version+1 WHERE id=$1")
	_, err := a.TransactionInverse(ctx, s.budgetID, remove)
	require.NoError(t, err)
	accounts := NewAccountRepository(pool)
	setClosed := func(closed bool) {
		_, err := accounts.Update(ctx, s.budgetID, s.accountID, model.Account{Name: "Wallet", Closed: closed})
		require.NoError(t, err)
	}
	setClosed(true)
	_, err = a.TransactionInverse(ctx, s.budgetID, remove)
	require.ErrorContains(t, err, "Reopen")
	require.ErrorContains(t, undo(a, s.budgetID, remove), "Reopen")
	setClosed(false)
	require.NoError(t, undo(a, s.budgetID, remove))
	mustExec(t, pool, "INSERT INTO transactions(budget_id,account_id,date,amount,status) VALUES ($1,$2,'2026-12-01',700,'MANUAL')", s.budgetID, s.accountID)
	note := change("UPDATE_TRANSACTION", "UPDATE transactions SET note='edited',version=version+1 WHERE id=$1")
	setClosed(true)
	require.NoError(t, undo(a, s.budgetID, note))

	// Moving a payment out of a closed account also changes its balance.
	setClosed(false)
	mustExec(t, pool, "UPDATE transactions SET account_id=$1,version=version+1 WHERE id=$2", s.account2ID, id)
	move := change("UPDATE_TRANSACTION", "UPDATE transactions SET account_id=$2,version=version+1 WHERE id=$1", s.accountID)
	setClosed(true)
	require.ErrorContains(t, undo(a, s.budgetID, move), "Reopen")
}
