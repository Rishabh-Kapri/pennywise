package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestDatedAccountOpening(t *testing.T) {
	ctx := context.Background()
	db, txns, s := setup(t)
	repo := NewAccountRepository(db)
	start, opening := "2026-03-15", 1000.50
	a, err := repo.Create(ctx, model.Account{BudgetID: s.budgetID, Name: "Partner", Type: "checking", BudgetStartDate: &start, BudgetOpeningBalance: &opening})
	require.NoError(t, err)
	s.accountID = a.ID
	mustCreate(t, txns, newTxn(s, start, -100))
	check := func(before float64) {
		t.Helper()
		var past, current, worth, budget, earlier, assigned float64
		require.NoError(t, db.QueryRow(ctx, `SELECT account_balance_at($1,$2,'2026-03-14'),account_balance_at($1,$2,'2026-03-15'),
 (SELECT sum(amount) FROM account_ledger WHERE budget_id=$1 AND account_id=$2),
 (SELECT sum(amount) FROM budget_transactions WHERE budget_id=$1 AND account_id=$2),
 (SELECT count(*) FROM budget_transactions WHERE budget_id=$1 AND account_id=$2 AND date<'2026-03-15'),
 (SELECT sum(activity) FROM category_flows WHERE budget_id=$1 AND month='2026-03')`, s.budgetID, a.ID).Scan(&past, &current, &worth, &budget, &earlier, &assigned))
		require.Equal(t, before, past)
		require.Equal(t, 0., earlier)
		for _, v := range []float64{current, worth, budget, assigned} {
			require.Equal(t, 900.5, v)
		}
		accounts, err := repo.GetAll(ctx, s.budgetID)
		require.NoError(t, err)
		for _, got := range accounts {
			if got.ID == a.ID {
				require.Equal(t, 900.5, got.Balance)
				require.Equal(t, start, *got.BudgetStartDate)
				return
			}
		}
		t.Fatal("missing account")
	}
	check(0)
	mustCreate(t, txns, newTxn(s, "2026-03-14", 555))
	mustCreate(t, txns, newTxn(s, "2026-02-01", -5))
	check(550)
	mustCreate(t, txns, newTxn(s, "2026-03-16", 10))
	day := "2026-03-16"
	page, err := txns.GetAllNormalized(ctx, s.budgetID, &model.TransactionFilter{AccountIDs: []uuid.UUID{a.ID}, StartDate: &day})
	require.NoError(t, err)
	require.Len(t, page.Data, 1)
	require.Equal(t, 910.5, page.Data[0].Balance)
}

func TestCardOpeningReducesReadyToAssignOnce(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	day, debt := "2026-05-12", -1200.25
	card, err := NewAccountRepository(m.pool).Create(ctx, model.Account{BudgetID: m.budgetID, Name: "Partner card", Type: "creditCard", BudgetStartDate: &day, BudgetOpeningBalance: &debt})
	require.NoError(t, err)
	m.create(t, m.txn(card.ID, &m.categories[0], "2026-04-30", -500))
	m.create(t, m.txn(card.ID, &m.categories[0], day, -50))
	ready, err := m.categoryRepo.GetInflowBalance(ctx, m.budgetID)
	require.NoError(t, err)
	require.Equal(t, debt, ready)
	var total float64
	require.NoError(t, m.pool.QueryRow(ctx, `SELECT sum(available_balance) FROM category_balances_by_month WHERE budget_id=$1 AND month='2026-05'`, m.budgetID).Scan(&total))
	require.Equal(t, debt-50, total)
}
