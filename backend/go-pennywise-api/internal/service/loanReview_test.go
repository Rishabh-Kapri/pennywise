package service

import (
	"fmt"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestLoanReviews(t *testing.T) {
	home, top := uuid.New(), uuid.New()
	first, topFirst := "2025-04-10", "2025-04-10"
	loans := []model.LoanBalanceInput{
		{AccountID: home, StartDate: "2025-02-22", FirstPayment: &first, OriginalBalance: 4000000, InterestRate: 9, MonthlyPayment: 36000},
		{AccountID: top, StartDate: "2025-02-22", FirstPayment: &topFirst, OriginalBalance: 1000000, InterestRate: 9, MonthlyPayment: 9000},
	}
	payment := func(date string, total float64, review bool) model.LoanPayment {
		return model.LoanPayment{ID: uuid.New(), Version: 1, SourceID: home, Date: date, Total: total, Review: review,
			Parts: []model.LoanPart{{AccountID: home}, {AccountID: top}}}
	}
	links := func(payments ...model.LoanPayment) model.LoanLinks {
		return model.LoanLinks{
			Terms: []model.LoanTermRow{{AccountID: home, EffectiveOn: "2025-02-22", Amount: 36000, Rate: 9, Base: true},
				{AccountID: top, EffectiveOn: "2025-02-22", Amount: 9000, Rate: 9, Base: true}},
			Plans:    []model.LoanSplit{{SourceID: home, EffectiveOn: "2025-02-22"}},
			Payments: payments,
		}
	}
	amounts := func(r model.LoanReview) []float64 { return []float64{r.Parts[0].Amount, r.Parts[1].Amount} }

	t.Run("a repeated amount is one question", func(t *testing.T) {
		payments := []model.LoanPayment{}
		for m := 12; m >= 4; m-- {
			payments = append(payments, payment(fmt.Sprintf("2025-%02d-10", m), 45512.37, true))
		}
		interest := 5000000 * 0.09 / 365 * 17 // the lender counts a day more
		payments = append(payments, payment("2025-03-10", float64(cents(interest))/100, true))
		got := loanReviews(links(payments...), loans)
		require.Len(t, got, 2)
		require.Len(t, got[0].Payments, 9)
		require.Equal(t, "2025-04-10", got[0].Payments[0].Date)
		require.Equal(t, []float64{36512.37, 9000}, amounts(got[0]))
		require.Empty(t, got[0].Reason)
		require.True(t, got[0].CanContinue)

		require.Equal(t, "interest", got[1].Reason)
		require.False(t, got[1].CanContinue)
		require.InDelta(t, interest*0.8, got[1].Parts[0].Amount, 0.01)
		require.Equal(t, cents(got[1].Total), cents(got[1].Parts[0].Amount)+cents(got[1].Parts[1].Amount))
	})
	t.Run("interest on a new loan beside an EMI", func(t *testing.T) {
		old := loans[0]
		old.StartDate, old.FirstPayment = "2024-01-05", new(string)
		*old.FirstPayment = "2024-02-10"
		got := loanReviews(links(payment("2025-03-10", 36000+3945, true)), []model.LoanBalanceInput{old, loans[1]})
		require.Equal(t, "interest", got[0].Reason)
		require.Equal(t, []float64{36000, 3945}, amounts(got[0]))
	})
	t.Run("interest added to the first EMI", func(t *testing.T) {
		got := loanReviews(links(payment("2025-04-10", 45000+19726, true)), loans)
		require.Equal(t, "interest", got[0].Reason)
		require.InDelta(t, 9000+19726*0.2, got[0].Parts[1].Amount, 0.01)
	})
	t.Run("other reasons", func(t *testing.T) {
		manual := payment("2025-06-10", 50000, false)
		manual.Manual, manual.Parts[0].Amount, manual.Parts[1].Amount = true, 40000, 10000
		got := loanReviews(links(payment("2025-10-10", 100, true), payment("2025-09-10", 50000, true),
			payment("2025-08-10", 9000, true), payment("2025-07-10", 45000.6, true), manual), loans)
		require.Len(t, got, 4)
		require.Equal(t, []float64{80, 20}, amounts(got[0]))
		require.Equal(t, "earlier", got[1].Reason)
		require.Equal(t, []float64{40000, 10000}, amounts(got[1]))
		require.Equal(t, "single", got[2].Reason)
		require.Equal(t, []float64{0, 9000}, amounts(got[2]))
		require.Equal(t, "rounding", got[3].Reason)
		require.Equal(t, []float64{36000.6, 9000}, amounts(got[3]))
	})
	t.Run("a new EMI can't replace a payment that already matches", func(t *testing.T) {
		got := loanReviews(links(payment("2025-08-10", 45000, false), payment("2025-07-10", 45500, true)), loans)
		require.False(t, got[0].CanContinue)
	})
}
