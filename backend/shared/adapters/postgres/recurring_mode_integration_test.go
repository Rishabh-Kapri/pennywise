package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/stretchr/testify/require"
)

func TestRecurringEditInvalidatesPendingRun(t *testing.T) {
	for _, tc := range []struct {
		from, to string
		amount   float64
	}{
		{model.RecurringModeCreate, model.RecurringModeTrack, -600},
		{model.RecurringModeTrack, model.RecurringModeCreate, -600},
		{model.RecurringModeCreate, model.RecurringModeCreate, -700},
	} {
		t.Run(tc.from+"-to-"+tc.to, func(t *testing.T) {
			ctx := context.Background()
			m := newMoneyBudget(t)
			repo := NewRecurringTransactionRepository(m.pool)
			rule, err := repo.Create(ctx, m.budgetID, model.RecurringTransaction{
				Name: "Rent", AccountID: m.checking, PayeeID: &m.payee, Amount: -600,
				Frequency: model.RecurringFrequencyMonthly, IntervalCount: 1,
				NextDate: "2026-12-01", Mode: tc.from,
			})
			require.NoError(t, err)
			due, err := repo.GetDue(ctx, string(rule.NextDate), &m.budgetID, tc.from)
			require.NoError(t, err)
			require.Len(t, due, 1)

			// Save the edit between the worker's read and its reservation.
			edit := due[0]
			edit.Mode, edit.Amount = tc.to, tc.amount
			require.NoError(t, repo.Update(ctx, m.budgetID, rule.ID, edit))
			moved, err := repo.MarkRun(ctx, due[0], "2027-01-01")
			require.NoError(t, err)
			saved, err := repo.GetById(ctx, m.budgetID, rule.ID)
			require.NoError(t, err)
			require.Equal(t, tc.to, saved.Mode)
			t.Logf("before=%s saved=%s amount=%.0f moved=%t next=%s", tc.from, saved.Mode, saved.Amount, moved, saved.NextDate)
			require.False(t, moved, "old worker claimed a changed rule")
			require.Equal(t, rule.NextDate, saved.NextDate)
			require.Equal(t, rule.LastRunDate, saved.LastRunDate)

			moved, err = repo.MarkRun(ctx, *saved, "2027-01-01")
			require.NoError(t, err)
			require.True(t, moved, "the edited rule can still claim the occurrence")
		})
	}
}
