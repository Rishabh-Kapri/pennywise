package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestHistoricalTransfer(t *testing.T) {
	ctx := context.Background()
	db, txns, s := setup(t)
	r := NewAudit(db)
	b := s.budgetID
	mustExec(t, db, `WITH p AS (INSERT INTO payees(budget_id,name,transfer_account_id)
 SELECT budget_id,'Transfer : '||name,id FROM accounts WHERE budget_id=$1 RETURNING id,transfer_account_id)
 UPDATE accounts a SET transfer_payee_id=p.id FROM p WHERE a.id=p.transfer_account_id`, b)
	debit := mustCreate(t, txns, newTxn(s, "2026-01-31", -10000))
	income := newTxn(s, "2026-02-01", 10000)
	income.AccountID = &s.account2ID
	income.CategoryID = nil
	credit := mustCreate(t, txns, income)
	income.Date = "2026-02-09"
	mustCreate(t, txns, income)
	for _, id := range []uuid.UUID{debit.ID, credit.ID} {
		mustExec(t, db, `INSERT INTO transaction_sources(budget_id,transaction_id,kind,raw_text,ref) VALUES($1,$2,'SMS','hidden','12345678')`, b, id)
	}
	list := func() []model.HistoricalTransfer {
		pairs, err := r.TransferCandidates(ctx, b)
		require.NoError(t, err)
		return pairs
	}
	income.Date = "2026-01-31"
	other := mustCreate(t, txns, income)
	ambiguous := list()
	require.Len(t, ambiguous, 2)
	require.True(t, ambiguous[0].Ambiguous)
	require.True(t, ambiguous[0].ReferenceMatch)
	require.False(t, ambiguous[1].ReferenceMatch)
	mustExec(t, db, `INSERT INTO transaction_sources(budget_id,transaction_id,kind,raw_text,ref) VALUES($1,$2,'SMS','hidden','87654321')`, b, other.ID)
	pairs := list()
	require.Len(t, pairs, 1)
	p := pairs[0]
	require.True(t, p.ReferenceMatch)
	require.False(t, p.Ambiguous)
	require.ErrorIs(t, r.ResolveTransfer(ctx, b, ambiguous[1], false), repository.ErrAuditConflict)
	require.Equal(t, debit.ID, p.Debit.ID)
	require.Equal(t, credit.ID, p.Credit.ID)
	op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "LINK_TRANSFER"}
	link := func(pair model.HistoricalTransfer) error {
		return r.Do(ctx, op, func(ctx context.Context) error { return r.ResolveTransfer(ctx, b, pair, false) })
	}
	stale := p
	stale.Credit.Version++
	require.ErrorIs(t, link(stale), repository.ErrAuditConflict)
	mustExec(t, db, `UPDATE accounts SET budget_start_date='2026-02-02',budget_opening_balance=10000 WHERE id=$1`, s.account2ID)
	require.NoError(t, link(p))
	var activity float64
	require.NoError(t, db.QueryRow(ctx, `SELECT sum(activity) FROM category_flows WHERE budget_id=$1 AND category_id=$2 AND month='2026-01'`, b, s.categoryID).Scan(&activity))
	require.Equal(t, -10000., activity)
	require.Empty(t, list())
	var count int
	require.NoError(t, db.QueryRow(ctx, `SELECT count(*) FROM transactions WHERE budget_id=$1 AND category_id IS NULL AND ((id=$2 AND transfer_transaction_id=$3 AND amount=-10000 AND date='2026-01-31') OR (id=$3 AND transfer_transaction_id=$2 AND amount=10000 AND date='2026-02-01'))`, b, debit.ID, credit.ID).Scan(&count))
	require.Equal(t, 2, count)
	require.NoError(t, undo(r, b, op.ID))
	pairs = list()
	require.Len(t, pairs, 1)
	require.Equal(t, p.Debit.Category, pairs[0].Debit.Category)
	require.Equal(t, p.Credit.Payee, pairs[0].Credit.Payee)
	require.NoError(t, r.ResolveTransfer(ctx, b, pairs[0], true))
	require.Empty(t, list())

	// A purchase refunded to another account isn't a transfer.
	purchase := mustCreate(t, txns, newTxn(s, "2026-03-13", -2084))
	refund := newTxn(s, "2026-03-13", 2084)
	refund.AccountID = &s.account2ID
	back := mustCreate(t, txns, refund)
	require.Empty(t, list(), "same payee and category")
	mustExec(t, db, `UPDATE transactions SET category_id=NULL WHERE id=$1`, back.ID)
	require.Len(t, list(), 1, "the same payee alone can be the owner's own name")
	mustExec(t, db, `UPDATE accounts SET type='creditCard' WHERE id=$1`, s.accountID)
	require.Empty(t, list(), "a card purchase refunded elsewhere")
	for _, id := range []uuid.UUID{purchase.ID, back.ID} {
		mustExec(t, db, `INSERT INTO transaction_sources(budget_id,transaction_id,kind,raw_text,ref) VALUES($1,$2,'SMS','hidden','99887766')`, b, id)
	}
	require.Len(t, list(), 1, "a matching reference is still suggested")
}

func TestLinkingTransferSettlesAPendingHalf(t *testing.T) {
	const manual, approved, pending = model.TransactionStatusManual, model.TransactionStatusApproved, model.TransactionStatusUnapproved
	for _, tt := range []struct{ debit, credit, wantDebit, wantCredit model.TransactionStatus }{
		{pending, manual, approved, manual},
		{approved, pending, approved, approved},
		{pending, pending, pending, pending},
		{manual, approved, manual, approved},
	} {
		t.Run(string(tt.debit+"+"+tt.credit), func(t *testing.T) {
			ctx := context.Background()
			db, txns, s := setup(t)
			r := NewAudit(db)
			b := s.budgetID
			_, err := db.Exec(ctx, `WITH p AS (INSERT INTO payees(budget_id,name,transfer_account_id)
 SELECT budget_id,'Transfer : '||name,id FROM accounts WHERE budget_id=$1 RETURNING id,transfer_account_id)
 UPDATE accounts a SET transfer_payee_id=p.id FROM p WHERE a.id=p.transfer_account_id`, b)
			require.NoError(t, err)
			out := newTxn(s, "2026-01-31", -10000)
			out.Status = tt.debit
			debit := mustCreate(t, txns, out)
			in := newTxn(s, "2026-01-31", 10000)
			in.AccountID, in.Status, in.CategoryID = &s.account2ID, tt.credit, nil
			credit := mustCreate(t, txns, in)
			statuses := func(wantDebit, wantCredit model.TransactionStatus) {
				t.Helper()
				for id, want := range map[uuid.UUID]model.TransactionStatus{debit.ID: wantDebit, credit.ID: wantCredit} {
					got, err := txns.GetById(ctx, b, id)
					require.NoError(t, err)
					require.Equal(t, want, got.Status)
				}
			}
			pairs, err := r.TransferCandidates(ctx, b)
			require.NoError(t, err)
			require.Len(t, pairs, 1)
			op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "LINK_TRANSFER"}
			require.NoError(t, r.Do(ctx, op, func(ctx context.Context) error { return r.ResolveTransfer(ctx, b, pairs[0], false) }))
			statuses(tt.wantDebit, tt.wantCredit)
			undo := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "UNDO", Reverses: &op.ID}
			require.NoError(t, r.Do(ctx, undo, func(ctx context.Context) error {
				steps, err := r.TransactionInverse(ctx, b, op.ID)
				if err != nil {
					return err
				}
				return r.RestoreTransactions(ctx, b, steps)
			}))
			statuses(tt.debit, tt.credit)
		})
	}
}
