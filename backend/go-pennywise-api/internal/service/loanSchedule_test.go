package service

import (
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/stretchr/testify/require"
)

func TestLinkedLoanSchedule(t *testing.T) {
	loan := model.LoanBalanceInput{
		StartDate: "2025-01-01", OriginalBalance: 12000, InterestRate: 12, MonthlyPayment: 900,
		Terms:    []model.LoanTerm{{EffectiveOn: "2025-01-01", Amount: 500, Rate: 12}, {EffectiveOn: "2025-05-01", Amount: 600, Rate: 24}},
		Payments: map[string]float64{"2025-06": 0, "2025-08": 600},
	}
	months := loanSchedule(loan, "2025-08")
	require.Len(t, months, 8)
	// Before the first recorded payment, the terms of that month are assumed.
	for i, want := range []float64{0, 500, 500, 500, 600} {
		require.Equal(t, want, months[i].Payment, months[i].Month)
		require.Equal(t, i > 0, months[i].Assumed, months[i].Month)
	}
	// June awaits review and July is missing: neither may be invented.
	require.Zero(t, months[5].Payment)
	require.Zero(t, months[6].Payment)
	require.False(t, months[5].Assumed)
	require.False(t, months[6].Assumed)
	// April's interest uses 12%, June and July's 24%.
	require.InDelta(t, months[3].Balance*0.01, months[4].Interest, 1e-6)
	require.Equal(t, 600., months[7].Interest+months[7].Principal)

	// A later rate change leaves earlier months intact.
	before := loan
	before.Terms = loan.Terms[:1]
	require.Equal(t, loanSchedule(before, "2025-04"), months[:4])
}
