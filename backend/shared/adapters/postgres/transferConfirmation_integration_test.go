package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestTransferConfirmation(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	s := newSeed(t, pool)
	a := NewAudit(pool)
	left, right := uuid.New(), uuid.New()
	mustExec(t, pool, `INSERT INTO transactions(id,budget_id,account_id,date,amount,transfer_account_id,transfer_transaction_id)
 VALUES($1,$3,$4,'2026-12-31',-100,$5,$2),($2,$3,$5,'2026-12-31',100,$4,$1)`, left, right, s.budgetID, s.accountID, s.account2ID)
	check := func(first, second string) {
		t.Helper()
		pair, err := a.Transfer(ctx, s.budgetID, left)
		require.NoError(t, err)
		require.Empty(t, pair.Problem)
		require.Len(t, pair.Entries, 2)
		require.Equal(t, first, pair.Entries[0].Confirmation)
		require.Equal(t, second, pair.Entries[1].Confirmation)
	}
	check("PENDING", "PENDING")
	_, err := a.Transfer(ctx, uuid.New(), left)
	require.ErrorIs(t, err, repository.ErrNotFound)
	mustExec(t, pool, `INSERT INTO transaction_sources(budget_id,transaction_id,kind,raw_text,direction,amount,ref) VALUES($1,$2,'EMAIL','test','DEBIT',100,'123456')`, s.budgetID, left)
	check("EMAIL", "PENDING")
	sources := NewTransactionSourceRepository(pool)
	q := model.SourceMatchQuery{BudgetID: s.budgetID, AccountID: s.account2ID, Amount: 100, Kind: "EMAIL", Text: "second", On: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)}
	candidate, err := sources.FindTransferByRef(ctx, q, "123456", 2)
	require.NoError(t, err)
	require.NotNil(t, candidate)
	require.Equal(t, right, candidate.TransactionID)
	miss := func(q model.SourceMatchQuery, ref string) {
		t.Helper()
		candidate, err := sources.FindTransferByRef(ctx, q, ref, 2)
		require.NoError(t, err)
		require.Nil(t, candidate)
	}
	miss(q, "654321")
	wrong := q
	wrong.AccountID = s.accountID
	miss(wrong, "123456")
	wrong = q
	wrong.Amount = -100
	miss(wrong, "123456")
	wrong = q
	wrong.On = q.On.AddDate(0, 0, 3)
	miss(wrong, "123456")
	// A repeated reference must never pick an arbitrary transfer.
	otherLeft, otherRight := uuid.New(), uuid.New()
	mustExec(t, pool, `INSERT INTO transactions(id,budget_id,account_id,date,amount,transfer_account_id,transfer_transaction_id)
 VALUES($1,$3,$4,'2026-12-31',-100,$5,$2),($2,$3,$5,'2026-12-31',100,$4,$1)`, otherLeft, otherRight, s.budgetID, s.accountID, s.account2ID)
	mustExec(t, pool, `INSERT INTO transaction_sources(budget_id,transaction_id,kind,raw_text,direction,amount,ref) VALUES($1,$2,'SMS','another','DEBIT',100,'123456')`, s.budgetID, otherLeft)
	miss(q, "123456")
	mustExec(t, pool, "UPDATE transactions SET deleted=true WHERE id IN ($1,$2)", otherLeft, otherRight)
	c := model.Checkpoint{StatementID: uuid.New(), AccountID: s.account2ID, Version: 1, Cutoff: "2026-12-31", Expected: 100}
	mustExec(t, pool, "INSERT INTO statement_imports(id,budget_id,file_name,file_hash,status) VALUES($1,$2,'test','test','ready')", c.StatementID, s.budgetID)
	op := model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: "VERIFY_BALANCE"}
	require.NoError(t, a.Do(ctx, op, func(ctx context.Context) error { return a.Verify(ctx, op, c) }))
	check("EMAIL", "RECONCILIATION")
	mustExec(t, pool, "INSERT INTO transactions(budget_id,account_id,date,amount) VALUES($1,$2,'2027-01-01',10)", s.budgetID, s.account2ID)
	check("EMAIL", "RECONCILIATION")
	mustExec(t, pool, "UPDATE transactions SET date='2026-12-30' WHERE budget_id=$1 AND amount=10", s.budgetID)
	check("EMAIL", "PENDING")
	mustExec(t, pool, "UPDATE transactions SET deleted=true WHERE budget_id=$1 AND amount=10", s.budgetID)
	check("EMAIL", "RECONCILIATION")
	mustExec(t, pool, "UPDATE statement_imports SET version=version+1 WHERE id=$1", c.StatementID)
	check("EMAIL", "PENDING")
	confirm := func(version int64) error {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: "CONFIRM_TRANSFER"}
		return a.Do(ctx, op, func(ctx context.Context) error { return a.ConfirmTransfer(ctx, op, right, version) })
	}
	require.ErrorIs(t, confirm(2), repository.ErrAuditConflict)
	require.NoError(t, confirm(1))
	check("EMAIL", "MANUAL")
	require.ErrorIs(t, confirm(1), repository.ErrAuditConflict)
	mustExec(t, pool, "UPDATE transactions SET version=2 WHERE id=$1", right)
	check("EMAIL", "PENDING")
	mustExec(t, pool, "UPDATE transactions SET amount=99 WHERE id=$1", right)
	pair, err := a.Transfer(ctx, s.budgetID, left)
	require.NoError(t, err)
	require.NotEmpty(t, pair.Problem)
	require.ErrorIs(t, confirm(2), repository.ErrAuditConflict)
	mustExec(t, pool, "UPDATE transactions SET amount=100, transfer_transaction_id=NULL WHERE id=$1", right)
	pair, err = a.Transfer(ctx, s.budgetID, left)
	require.NoError(t, err)
	require.Equal(t, "Inconsistent transfer links", pair.Problem)
	mustExec(t, pool, "UPDATE transactions SET transfer_transaction_id=$2 WHERE id=$1", right, left)
	mustExec(t, pool, `INSERT INTO transaction_sources(budget_id,transaction_id,kind,raw_text,direction,amount,statement_import_id) VALUES($1,$2,'STATEMENT_LINE','line','CREDIT',100,$3)`, s.budgetID, right, c.StatementID)
	check("EMAIL", "STATEMENT_LINE")
	mustExec(t, pool, "UPDATE statement_imports SET deleted=true WHERE id=$1", c.StatementID)
	check("EMAIL", "PENDING")
	mustExec(t, pool, "UPDATE transactions SET deleted=true WHERE id=$1", right)
	pair, err = a.Transfer(ctx, s.budgetID, left)
	require.NoError(t, err)
	require.Equal(t, "Missing counterpart", pair.Problem)
}
