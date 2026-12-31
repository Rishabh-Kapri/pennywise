package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestForecastBase(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	b, today := m.budgetID, "2026-06-10"
	post := func(account uuid.UUID, payee uuid.UUID, category *uuid.UUID, date string, amount float64) {
		t.Helper()
		mustExec(t, m.pool, `INSERT INTO transactions(id,budget_id,account_id,payee_id,category_id,date,amount,status) VALUES($1,$2,$3,$4,$5,$6,$7,'APPROVED')`, uuid.New(), b, account, payee, category, date, amount)
	}
	employer, gift := uuid.New(), uuid.New()
	mustExec(t, m.pool, `INSERT INTO payees(id,name,budget_id) VALUES($1,'Employer',$3),($2,'Aunt',$3)`, employer, gift, b)
	for _, month := range []string{"2026-03", "2026-04", "2026-05"} {
		post(m.checking, employer, &m.inflowID, month+"-28", 50000)
		post(m.checking, m.payee, &m.categories[0], month+"-10", -3000)
	}
	post(m.checking, gift, &m.inflowID, "2026-05-02", 1000)
	mustExec(t, m.pool, `INSERT INTO monthly_budgets(id,budget_id,category_id,month,budgeted) VALUES($1,$2,$3,'2026-06',4000),($4,$2,$3,'2026-07',2500)`, uuid.New(), b, m.categories[0], uuid.New())
	// A loan paid from checking last month, with a higher EMI from July.
	mustExec(t, m.pool, `INSERT INTO loan_metadata(id,account_id,interest_rate,original_balance,monthly_payment,loan_start_date) VALUES($1,$2,10,100000,5000,'2026-01-05')`, uuid.New(), m.loan)
	out, in := uuid.New(), uuid.New()
	mustExec(t, m.pool, `INSERT INTO transactions(id,budget_id,account_id,date,amount,status,transfer_account_id) VALUES($1,$2,$3,'2026-06-05',-5000,'APPROVED',$4)`, out, b, m.checking, m.loan)
	mustExec(t, m.pool, `INSERT INTO transactions(id,budget_id,account_id,date,amount,status,transfer_account_id) VALUES($1,$2,$3,'2026-06-05',5000,'APPROVED',$4)`, in, b, m.loan, m.checking)

	repo := NewForecastRepository(m.pool)
	require.NoError(t, repo.SetMinimum(ctx, b, m.checking, 2000))
	require.Error(t, repo.SetMinimum(ctx, b, m.loan, 2000), "only accounts that pay have one")
	require.Error(t, repo.SetMinimum(ctx, uuid.New(), m.checking, 2000))
	got, err := repo.ForecastBase(ctx, b, today)
	require.NoError(t, err)
	require.Equal(t, map[uuid.UUID]float64{m.checking: 2000}, got.Minimums)
	require.Equal(t, m.checking, *got.Main)
	require.Equal(t, m.loan, got.Transfers[m.transfer[m.loan]])
	require.Len(t, got.Income, 1, "a one-off gift isn't income to count on")
	require.Equal(t, []any{"Employer", 50000., "2026-05-28"}, []any{got.Income[0].Name, got.Income[0].Amount, got.Income[0].LastDate})
	require.Len(t, got.Loans, 1)
	require.Equal(t, []any{m.checking, "2026-06-05", 5000.}, []any{*got.Loans[0].PayerID, got.Loans[0].LastDate, got.Loans[0].Terms[0].Amount})
	require.InDelta(t, 6000./90+0, got.Everyday[m.checking], 40)
	require.Equal(t, 151000.-6500-5000, got.ReadyToAssign, "the EMI has no category")
	for _, c := range got.Categories {
		if c.ID == m.categories[0] {
			require.Equal(t, []any{3000., -5000., map[string]float64{"2026-07": 2500}}, []any{c.Usual, c.Available, c.Assigned})
		}
	}

	months, err := repo.HealthMonths(ctx, b, []uuid.UUID{m.categories[0]}, nil, "2026-05", "2026-06")
	require.NoError(t, err)
	require.Equal(t, []model.HealthMonth{{Month: "2026-05", Cash: 142000, Fund: -9000}, {Month: "2026-06", Cash: 137000, Fund: -5000}}, months)

	// A rule for the same payee or loan takes over from the guess.
	for payee, amount := range map[uuid.UUID]float64{employer: 50000, m.transfer[m.loan]: -5000} {
		mustExec(t, m.pool, `INSERT INTO recurring_transactions(id,budget_id,name,account_id,payee_id,amount,frequency,next_date,anchor_day) VALUES($1,$2,'Rule',$3,$4,$5,'MONTHLY','2026-06-28',28)`, uuid.New(), b, m.checking, payee, amount)
	}
	got, err = repo.ForecastBase(ctx, b, today)
	require.NoError(t, err)
	require.Empty(t, got.Income)
	require.Empty(t, got.Loans)
	mustExec(t, m.pool, `UPDATE recurring_transactions SET payee_id=$2,amount=-1 WHERE budget_id=$1 AND amount<0`, b, m.payee)
	months, err = repo.HealthMonths(ctx, b, nil, nil, "2026-05", "2026-05")
	require.NoError(t, err)
	require.Equal(t, 3000., months[0].Fixed, "history counts from before the rule")
	require.NoError(t, repo.SetMinimum(ctx, b, m.checking, 0))
	got, err = repo.ForecastBase(ctx, b, time.Now().Format(time.DateOnly))
	require.NoError(t, err)
	require.Empty(t, got.Minimums)
}

func TestForecastBaseEntriesAhead(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	b, today := m.budgetID, "2026-06-10"
	m.create(t, m.txn(m.checking, &m.inflowID, today, 1000))
	far := m.create(t, m.txn(m.checking, &m.inflowID, "2026-08-05", 9000))
	out, in := m.transferPair(t, m.checking, m.savings, nil, "2026-06-15", -300)
	split := m.create(t, m.txn(m.checking, &m.categories[0], "2026-06-20", -100))
	mustExec(t, m.pool, `UPDATE transactions SET category_parts=jsonb_build_array(jsonb_build_object('categoryId',$2::text,'amount',-60),jsonb_build_object('categoryId',$3::text,'amount',-40)) WHERE id=$1`, split.ID, m.categories[0], m.categories[1])
	rejected, deleted := m.create(t, m.txn(m.checking, nil, "2026-06-16", -5)), m.create(t, m.txn(m.checking, nil, "2026-06-16", -6))
	mustExec(t, m.pool, `UPDATE transactions SET status='REJECTED' WHERE id=$1`, rejected.ID)
	mustExec(t, m.pool, `UPDATE transactions SET deleted=TRUE WHERE id=$1`, deleted.ID)
	mustExec(t, m.pool, `INSERT INTO bills(budget_id,party,billed,due_date,period,transaction_id) VALUES($1,'Shop',100,'2026-06-20','2026-06-20',$2)`, b, split.ID)
	// One that opens later holds nothing yet.
	start, opening := "2026-07-01", 250.
	accounts := NewAccountRepository(m.pool)
	opens, err := accounts.Create(ctx, model.Account{BudgetID: b, Name: "New", Type: "savings", BudgetStartDate: &start, BudgetOpeningBalance: &opening})
	require.NoError(t, err)

	base, err := NewForecastRepository(m.pool).ForecastBase(ctx, b, today)
	require.NoError(t, err)
	amounts, named := map[uuid.UUID][]float64{}, map[uuid.UUID]model.LaterEntry{}
	for _, e := range base.Later {
		amounts[e.ID] = append(amounts[e.ID], e.Amount)
		named[e.ID] = e
	}
	require.Equal(t, map[uuid.UUID][]float64{far.ID: {9000}, out.ID: {-300}, in.ID: {300}, split.ID: amounts[split.ID], uuid.Nil: {250}}, amounts)
	require.ElementsMatch(t, []float64{-60, -40}, amounts[split.ID])
	require.Equal(t, []any{-100., true}, []any{named[split.ID].Total, named[split.ID].Settles})
	require.Equal(t, []any{m.savings, in.ID, "2026-06-15"}, []any{*named[out.ID].TransferAccountID, *named[out.ID].TransferID, named[out.ID].Date})
	require.Equal(t, []any{"Shop", false}, []any{named[far.ID].Name, named[far.ID].Settles})
	require.Equal(t, opens.ID, named[uuid.Nil].AccountID)

	// Taking them off the listed balance leaves what the account holds today.
	listed, err := accounts.GetAll(ctx, b)
	require.NoError(t, err)
	for _, a := range listed {
		held := a.Balance
		for _, e := range base.Later {
			if e.AccountID == a.ID {
				held -= e.Amount
			}
		}
		var now float64
		require.NoError(t, m.pool.QueryRow(ctx, `SELECT account_balance_at($1,$2,$3::text::date)`, b, a.ID, today).Scan(&now))
		require.InDelta(t, now, held, 0.001, a.Name)
	}
}

func TestForecastBaseLoanPaidAhead(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	mustExec(t, m.pool, `INSERT INTO loan_metadata(id,account_id,interest_rate,original_balance,monthly_payment,loan_start_date) VALUES($1,$2,10,100000,5000,'2026-01-05')`, uuid.New(), m.loan)
	last := func() string {
		t.Helper()
		base, err := NewForecastRepository(m.pool).ForecastBase(ctx, m.budgetID, "2026-06-10")
		require.NoError(t, err)
		require.Len(t, base.Loans, 1)
		return base.Loans[0].LastDate
	}
	m.transferPair(t, m.checking, m.loan, nil, "2026-09-05", -5000)
	require.Equal(t, "2026-09-05", last(), "the only payment there is")
	m.transferPair(t, m.checking, m.loan, nil, "2026-06-05", -5000)
	require.Equal(t, "2026-06-05", last(), "July and August are still to be paid")
}
