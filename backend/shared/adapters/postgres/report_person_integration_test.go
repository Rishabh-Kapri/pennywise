package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestReportPerson(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	r := NewReportRepository(m.pool)
	h := NewHousehold(m.pool)
	require.NoError(t, h.AddPerson(ctx, m.budgetID, "Alex"))
	require.NoError(t, h.AddPerson(ctx, m.budgetID, "Taylor"))
	people, err := h.Get(ctx, m.budgetID, nil)
	require.NoError(t, err)
	alex, taylor := people.People[0].ID, people.People[1].ID
	const start, end = "2026-04-01", "2026-05-01"
	// Before setup a transaction is unattributed, even on a later joint account.
	m.create(t, m.txn(m.savings, &m.categories[0], start, -50))
	op := model.AuditOperation{ID: uuid.New(), BudgetID: m.budgetID, Kind: "SET_ACCOUNT_OWNERS"}
	require.NoError(t, NewAudit(m.pool).Do(ctx, op, func(ctx context.Context) error {
		for account, owners := range map[uuid.UUID][]uuid.UUID{m.checking: {alex}, m.savings: {alex, taylor}, m.loan: {taylor}} {
			if err := h.SetOwners(ctx, op, model.Ownership{AccountID: account, Owners: owners}); err != nil {
				return err
			}
		}
		return nil
	}))
	m.create(t, m.txn(m.savings, &m.inflowID, "2026-03-12", 1000))
	salary := m.create(t, m.txn(m.savings, &m.inflowID, start, 3000))
	require.NoError(t, h.Attribute(ctx, m.budgetID, salary.ID, model.Attribution{Version: 1, Type: "INDIVIDUAL", PersonID: &taylor}))
	m.create(t, m.txn(m.checking, &m.categories[0], start, -600))
	m.create(t, m.txn(m.savings, &m.categories[0], start, -100))
	partner := m.create(t, m.txn(m.savings, &m.categories[0], start, -400))
	require.NoError(t, h.Attribute(ctx, m.budgetID, partner.ID, model.Attribution{Version: 1, Type: "INDIVIDUAL", PersonID: &taylor}))
	_, err = m.pool.Exec(ctx, `INSERT INTO loan_metadata(account_id,interest_rate,original_balance,monthly_payment,loan_start_date) VALUES($1,7,5000,300,'2026-01-01')`, m.loan)
	require.NoError(t, err)
	m.transferPair(t, m.checking, m.loan, nil, start, -300)
	for _, tc := range []struct {
		person                model.ReportPerson
		spent, income, assets float64
		loans                 int
	}{
		{model.ReportPerson(alex.String()), 600, 0, -900, 0},
		{model.ReportPerson(taylor.String()), 400, 3000, 0, 1},
		{model.ReportJoint, 100, 0, 3450, 0},
		{model.ReportUnknown, 50, 0, 0, 0},
		{model.ReportPerson(uuid.NewString()), 0, 0, 0, 0},
		{"", 1150, 3000, 2550, 1},
	} {
		view := r.ForPerson(tc.person)
		rows, err := view.GetCashFlowSpendingRows(ctx, m.budgetID, start, end, nil, nil, nil)
		require.NoError(t, err)
		var spent, income float64
		for _, row := range rows {
			spent -= row.Net
		}
		require.Equal(t, tc.spent, spent)
		incomes, err := view.GetCashFlowIncomeRows(ctx, m.budgetID, start, end, nil, nil)
		require.NoError(t, err)
		for _, row := range incomes {
			income += row.Amount
		}
		require.Equal(t, tc.income, income)
		points, err := view.GetNetWorthByMonth(ctx, m.budgetID, start, start, start, end, nil)
		require.NoError(t, err)
		require.Equal(t, tc.assets, points[0].Assets)
		transfers, err := view.GetTransferFlowRows(ctx, m.budgetID, start, end, nil, nil)
		require.NoError(t, err)
		require.Len(t, transfers, tc.loans)
		loans, err := view.GetLoanBalanceInputs(ctx, m.budgetID, end, nil)
		require.NoError(t, err)
		require.Len(t, loans, tc.loans)
	}
	rows, err := r.ForPerson(model.ReportPerson(alex.String())).GetExpenseRows(ctx, m.budgetID, start, end, []uuid.UUID{m.savings}, nil, nil)
	require.NoError(t, err)
	require.Empty(t, rows)
}
