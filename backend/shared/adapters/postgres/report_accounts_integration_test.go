package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A transfer shows under the account filter from either side. The other cash
// flow figures stay with the budget account that booked them.
func TestCashFlowByAccount(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	r := NewReportRepository(m.pool)
	gold, fund, unused := uuid.New(), uuid.New(), uuid.New()
	for id, name := range map[uuid.UUID]string{gold: "Gold", fund: "Fund", unused: "Unused"} {
		addAccount(t, m.pool, m.budgetID, id, name, "asset")
		m.transfer[id] = uuid.New()
		mustExec(t, m.pool, `INSERT INTO payees (id, name, budget_id, transfer_account_id) VALUES ($1, $2, $3, $4)`,
			m.transfer[id], "Transfer : "+name, m.budgetID, id)
	}
	opening := uuid.New()
	mustExec(t, m.pool, `INSERT INTO payees (id, name, budget_id) VALUES ($1, 'Starting Balance', $2)`, opening, m.budgetID)
	mustExec(t, m.pool, `UPDATE budgets SET metadata = metadata || jsonb_build_object('startingBalPayeeId', $2::text) WHERE id = $1`, m.budgetID, opening)

	const day = "2026-04-10"
	start := m.txn(m.checking, &m.inflowID, day, 9000)
	start.PayeeID = &opening
	m.create(t, start)
	m.create(t, m.txn(m.checking, &m.inflowID, day, 5000))
	m.create(t, m.txn(m.checking, &m.categories[0], day, -80))
	m.create(t, m.txn(m.savings, &m.categories[0], day, -20))
	m.transferPair(t, m.checking, gold, nil, day, -4500)
	m.transferPair(t, m.savings, gold, &m.categories[0], day, -1000)
	m.transferPair(t, m.checking, fund, nil, day, -700)
	m.transferPair(t, gold, m.checking, nil, day, -300) // money back
	m.transferPair(t, gold, fund, nil, day, -250)       // never touches a budget account
	m.transferPair(t, m.checking, m.savings, nil, day, -60)

	type flow struct{ in, out float64 }
	type flows map[uuid.UUID]flow
	for _, tc := range []struct {
		name                     string
		accounts                 []uuid.UUID
		transfers                flows
		income, opening, expense float64
	}{
		{"no filter", nil, flows{gold: {300, 5500}, fund: {0, 700}}, 5000, 9000, 100},
		{"checking", []uuid.UUID{m.checking}, flows{gold: {300, 4500}, fund: {0, 700}}, 5000, 9000, 80},
		{"savings", []uuid.UUID{m.savings}, flows{gold: {0, 1000}}, 0, 0, 20},
		{"gold", []uuid.UUID{gold}, flows{gold: {300, 5500}}, 0, 0, 0},
		{"fund", []uuid.UUID{fund}, flows{fund: {0, 700}}, 0, 0, 0},
		{"both assets", []uuid.UUID{gold, fund}, flows{gold: {300, 5500}, fund: {0, 700}}, 0, 0, 0},
		{"both sides", []uuid.UUID{m.savings, gold}, flows{gold: {300, 5500}}, 0, 0, 20},
		{"every account", []uuid.UUID{m.checking, m.savings, gold, fund}, flows{gold: {300, 5500}, fund: {0, 700}}, 5000, 9000, 100},
		{"unused asset", []uuid.UUID{unused}, flows{}, 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := model.ReportParams{BudgetID: m.budgetID, Start: "2026-04-01", End: "2026-05-01", AccountIDs: tc.accounts}
			rows, err := r.GetTransferFlowRows(ctx, q)
			require.NoError(t, err)
			got := flows{}
			for _, row := range rows {
				got[row.AccountID] = flow{row.In, row.Out}
			}
			assert.Equal(t, tc.transfers, got, "transfers")

			var income, opening, expense float64
			incomes, err := r.GetIncomeRows(ctx, q)
			require.NoError(t, err)
			for _, row := range incomes {
				if row.Opening {
					opening += row.Amount
				} else {
					income += row.Amount
				}
			}
			spending, err := r.GetCashFlowSpendingRows(ctx, q)
			require.NoError(t, err)
			for _, row := range spending {
				expense -= row.Net
			}
			assert.Equal(t, tc.income, income, "income")
			assert.Equal(t, tc.opening, opening, "opening balances")
			assert.Equal(t, tc.expense, expense, "spending")
		})
	}
}
