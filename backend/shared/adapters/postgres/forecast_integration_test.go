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

func TestForecastEverydayRecurringSpending(t *testing.T) {
	m := newMoneyBudget(t)
	repo := NewForecastRepository(m.pool)
	// Only the 2250 purchase matches the active expense. The other 450 still counts over 90 days.
	mustExec(t, m.pool, `INSERT INTO transactions(id,budget_id,account_id,payee_id,date,amount,status) VALUES
		($1,$4,$5,$6,'2026-09-01',40000,'APPROVED'),
		($2,$4,$5,$6,'2026-11-02',-2250,'APPROVED'),
		($3,$4,$5,$6,'2026-11-09',-450,'APPROVED')`, uuid.New(), uuid.New(), uuid.New(), m.budgetID, m.checking, m.payee)

	for _, tc := range []struct {
		name    string
		account uuid.UUID
		amount  int
		paused  bool
		end     string
		want    float64
	}{
		{"paused income elsewhere", m.savings, 30, true, "", 30},
		{"paused expense", m.checking, -2250, true, "", 30},
		{"income", m.checking, 2250, false, "", 30},
		{"expense elsewhere", m.savings, -2250, false, "", 30},
		{"ended expense", m.checking, -2250, false, "2026-12-15", 30},
		{"matching expense", m.checking, -2250, false, "", 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := uuid.New()
			mustExec(t, m.pool, `INSERT INTO recurring_transactions(id,budget_id,name,account_id,payee_id,amount,paused,frequency,next_date,anchor_day,end_date)
				VALUES($1,$2,'Rule',$3,$4,$5,$6,'MONTHLY','2027-01-15',15,NULLIF($7,''))`, id, m.budgetID, tc.account, m.payee, tc.amount, tc.paused, tc.end)
			t.Cleanup(func() { mustExec(t, m.pool, `DELETE FROM recurring_transactions WHERE id=$1`, id) })
			got, err := repo.ForecastBase(context.Background(), m.budgetID, "2026-12-30")
			require.NoError(t, err)
			require.Equal(t, tc.want, got.Everyday[m.checking])
		})
	}
}
