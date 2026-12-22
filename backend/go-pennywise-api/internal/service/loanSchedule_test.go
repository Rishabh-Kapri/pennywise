package service

import (
	"math"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/stretchr/testify/require"
)

func TestLoanTermsHistory(t *testing.T) {
	loan := model.LoanBalanceInput{
		StartDate: "2025-01-01", OriginalBalance: 12000, InterestRate: 12, MonthlyPayment: 500,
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
	require.InDelta(t, months[3].Balance*0.01, months[4].Interest, 1e-6)

	// A later rate change leaves earlier months intact.
	before := loan
	before.Terms = nil
	require.Equal(t, loanSchedule(before, "2025-04"), months[:4])
}

// The lender's own arithmetic: balance = balance*(1+r/12) - EMI.
func TestLoanScheduleMatchesLender(t *testing.T) {
	first := "2022-05-05"
	loan := model.LoanBalanceInput{
		StartDate: "2022-04-05", FirstPayment: &first, OriginalBalance: 4000000, InterestRate: 7, MonthlyPayment: 31000,
		Terms: []model.LoanTerm{{EffectiveOn: "2023-10-05", Amount: 31000, Rate: 8.5}, {EffectiveOn: "2026-01-05", Amount: 33000, Rate: 8}},
	}
	months := loanSchedule(loan, "2026-12")
	balance := 4000000.0
	at := map[string]float64{"2022-04": balance}
	for m := "2022-05"; m <= "2026-12"; m = addMonthsToKey(m, 1) {
		// The EMI on the change date still pays interest for the month before it.
		rate, emi := 7.0, 31000.0
		if m > "2023-10" {
			rate = 8.5
		}
		if m > "2026-01" {
			rate = 8
		}
		if m >= "2026-01" {
			emi = 33000
		}
		balance += balance*rate/1200 - emi
		at[m] = balance
	}
	for _, m := range months {
		require.InDelta(t, at[m.Month], m.Balance, 0.01, m.Month)
	}
	day := func(s string) time.Time { d, _ := time.Parse(time.DateOnly, s); return d }
	require.InDelta(t, at["2026-11"], loanBalanceOn(loan, day("2026-12-04")), 0.01)
	require.InDelta(t, at["2026-12"], loanBalanceOn(loan, day("2026-12-05")), 0.01)
}

func TestOldPrepaymentKeepsAssumedEMIs(t *testing.T) {
	first, from := "2025-02-01", "2025-06-01"
	loan := model.LoanBalanceInput{StartDate: "2025-01-01", FirstPayment: &first, PaymentsFrom: &from,
		OriginalBalance: 100000, MonthlyPayment: 1000, Payments: map[string]float64{"2025-03": 20000, "2025-07": 1000}}
	months := loanSchedule(loan, "2025-07")
	require.Equal(t, 21000., months[2].Payment)
	require.Equal(t, 1000., months[4].Payment)
	require.Zero(t, months[5].Payment) // June is tracked, and nothing was recorded
	require.Equal(t, 75000., months[6].Balance)
}

func TestLoanBeforeFirstEMI(t *testing.T) {
	first := "2025-04-10"
	loan := model.LoanBalanceInput{StartDate: "2025-01-20", FirstPayment: &first, OriginalBalance: 100000, InterestRate: 12, MonthlyPayment: 5000}
	months := loanSchedule(loan, "2025-04")
	require.Len(t, months, 4)
	// 20 Jan to 10 Mar is paid as interest alone; then one full period.
	preEMI := months[0].Payment + months[1].Payment + months[2].Payment
	require.InDelta(t, 100000*0.12*49/365, preEMI, 0.01)
	require.Equal(t, 100000., months[2].Balance)
	require.InDelta(t, 1000, months[3].Interest, 0.01)

	// The final assumed EMI stops at what is owed.
	loan.MonthlyPayment = 60000
	months = loanSchedule(loan, "2025-07")
	require.InDelta(t, 0, months[5].Balance, 1e-6)
	require.Less(t, months[4].Payment, 60000.)
	require.Zero(t, math.Round(months[5].Payment))

	// The 31st falls back to the end of a shorter month.
	d, _ := time.Parse(time.DateOnly, "2025-01-31")
	require.Equal(t, "2025-02-28", monthlyDue(d, "2025-02").Format(time.DateOnly))
}

// ₹5 lakh paid 20 days after the EMI: 20 days of interest are still owed on it.
func TestPrepaymentCountsFromItsDay(t *testing.T) {
	first := "2025-02-05"
	loan := model.LoanBalanceInput{StartDate: "2025-01-05", FirstPayment: &first,
		OriginalBalance: 4000000, InterestRate: 8.5, MonthlyPayment: 35000,
		Prepayments: []model.LoanPrepaid{{Date: "2025-03-25", Amount: 500000}}}
	months := loanSchedule(loan, "2025-05")
	plain := loan
	plain.Prepayments = nil
	before := loanSchedule(plain, "2025-05")
	require.Equal(t, before[:2], months[:2])

	march, april := months[2], months[3]
	require.InDelta(t, before[2].Balance-500000, march.Balance, 1e-6)
	require.Equal(t, 535000., march.Payment)
	require.Equal(t, 500000., march.Prepayment)
	require.True(t, march.Assumed, "a prepayment is not a recorded EMI")
	// 5 March to 5 April is 31 days; the prepaid money is owed for 20 of them.
	full := before[2].Balance * 0.085 / 12
	require.InDelta(t, full-500000*0.085/12*11/31, april.Interest, 1e-6)
	require.InDelta(t, months[3].Balance*0.085/12, months[4].Interest, 1e-6)

	// Before the EMI date, the days up to the prepayment still cost full interest.
	loan.Prepayments[0].Date = "2025-03-01"
	early := loanSchedule(loan, "2025-03")[2]
	require.InDelta(t, before[1].Balance*0.085/12-500000*0.085/12*4/28, early.Interest, 1e-6)

	day := func(s string) time.Time { d, _ := time.Parse(time.DateOnly, s); return d }
	require.InDelta(t, before[1].Balance-500000, loanBalanceOn(loan, day("2025-03-04")), 0.01)
	require.InDelta(t, early.Balance, loanBalanceOn(loan, day("2025-03-05")), 0.01)
}

func TestPrepaymentPaysOffLoan(t *testing.T) {
	first := "2025-02-05"
	loan := model.LoanBalanceInput{StartDate: "2025-01-05", FirstPayment: &first,
		OriginalBalance: 100000, InterestRate: 12, MonthlyPayment: 10000,
		Payments:    map[string]float64{"2025-02": 10000, "2025-03": 10000},
		Prepayments: []model.LoanPrepaid{{Date: "2025-03-01", Amount: 91000}}}
	months := loanSchedule(loan, "2025-06")
	require.Zero(t, months[2].Balance)
	require.InDelta(t, 91000*0.01*24/28, months[2].Interest, 1e-6)
	require.Equal(t, 101000., months[2].Payment)
	require.Zero(t, months[5].Payment)
}

func TestLowerEMIKeepsEndDate(t *testing.T) {
	first := "2025-02-05"
	loan := model.LoanBalanceInput{StartDate: "2025-01-05", FirstPayment: &first, OriginalBalance: 1000000, InterestRate: 9, MonthlyPayment: 20758.36}
	require.InDelta(t, 0, loanSchedule(loan, "2030-01")[60].Balance, 1)
	require.Equal(t, "2026-01-05", nextDue(loan, time.Date(2025, 12, 5, 0, 0, 0, 0, time.UTC)))
	require.Equal(t, first, nextDue(loan, time.Date(2025, 1, 20, 0, 0, 0, 0, time.UTC)))
	balance := loanBalanceOn(loan, time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC))
	loan.Prepayments = []model.LoanPrepaid{{Date: "2026-01-05", Amount: 200000}}
	loan.Terms = []model.LoanTerm{{EffectiveOn: "2026-02-05", Rate: 9, Amount: 20758.36 * (1 - 200000/balance)}}
	months := loanSchedule(loan, "2030-01")
	require.Greater(t, months[59].Balance, 10000.)
	require.InDelta(t, 0, months[60].Balance, 1)
}

func TestSettledLoanOwesNothing(t *testing.T) {
	first, settled := "2025-02-05", "2025-04-02"
	loan := model.LoanBalanceInput{StartDate: "2025-01-05", FirstPayment: &first, SettledOn: &settled,
		OriginalBalance: 100000, InterestRate: 12, MonthlyPayment: 5000, Payments: map[string]float64{"2025-04": 60000}}
	months := loanSchedule(loan, "2025-12")
	require.Len(t, months, 4)
	require.Zero(t, months[3].Balance)
	require.Equal(t, 60000., months[3].Payment)
	require.Less(t, months[3].Principal, 60000., "a write-off is not a repayment")
	require.Zero(t, loanBalanceOn(loan, time.Date(2025, 4, 3, 0, 0, 0, 0, time.UTC)))
	loan.Payments = nil
	require.Zero(t, loanSchedule(loan, "2025-12")[3].Payment, "no EMI is assumed after settling")
}
