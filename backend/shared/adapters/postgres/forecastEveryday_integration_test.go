package postgres

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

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
		{"price went up since", m.checking, -2500, false, "", 5},
		{"price went down since", m.checking, -2000, false, "", 5},
		{"another size of purchase", m.checking, -4000, false, "", 30},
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
