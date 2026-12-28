package service

import (
	"math"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// amortizeLoan returns the outstanding balance (positive) at the end of each
// month from the loan's start month to endMonth; see loanSchedule.
func amortizeLoan(loan model.LoanBalanceInput, endMonth string) map[string]float64 {
	balances := map[string]float64{}
	for _, m := range loanSchedule(loan, endMonth) {
		balances[m.Month] = m.Balance
	}
	return balances
}

// loanSchedule walks a loan month by month from its start month to endMonth.
// Each payment first clears the interest accrued so far, the rest reducing
// principal; Balance is the principal left after the month's payment, which is
// what a loan statement shows. Interest uses the rate in effect on each day.
//
// With a first EMI date, interest runs from due date to due date the way
// lenders charge it: a full period is a twelfth of the yearly rate, a broken one
// goes by days, and interest before the first full period is paid on its own.
// Without one, it accrues by calendar month after the month's payment.
//
// A marked prepayment reduces principal, and so interest, from the day it was made.
// Any other payment counts on the EMI date, so a late debit costs nothing extra.
//
// Months before the first recorded payment assume the EMI in effect was paid, so
// a loan that predates the app doesn't balloon. PaymentsFrom moves that point,
// adding anything recorded earlier to the assumed EMI. After it, a missing payment or
// one awaiting review is never assumed. An unparseable start yields no months.
func loanSchedule(loan model.LoanBalanceInput, endMonth string) []model.LoanMonth {
	months := []model.LoanMonth{}
	start, err := time.Parse("2006-01-02", loan.StartDate)
	if err != nil {
		if start, err = time.Parse("2006-01", loan.StartDate); err != nil {
			return months
		}
	}
	startMonth := start.Format("2006-01")
	startDay := start.Format(time.DateOnly)

	terms := []model.LoanTerm{{EffectiveOn: startDay, Amount: loan.MonthlyPayment, Rate: loan.InterestRate}}
	for _, term := range loan.Terms {
		if term.EffectiveOn > startDay {
			terms = append(terms, term)
		}
	}
	termOn := func(day string) model.LoanTerm {
		current := terms[0]
		for _, term := range terms[1:] {
			if term.EffectiveOn <= day {
				current = term
			}
		}
		return current
	}
	// interest on principal over [from, to), as a fraction of it
	interest := func(from, to time.Time, daysInYear float64) float64 {
		sum := 0.0
		for day := from; day.Before(to); day = day.AddDate(0, 0, 1) {
			sum += termOn(day.Format(time.DateOnly)).Rate / 100 / daysInYear
		}
		return sum
	}

	var firstDue time.Time
	anchored := false
	if loan.FirstPayment != nil {
		if first, err := time.Parse(time.DateOnly, *loan.FirstPayment); err == nil && !first.Before(start) {
			firstDue, anchored = first, true
		}
	}
	firstDueMonth := firstDue.Format("2006-01")

	firstPaid := ""
	for month := range loan.Payments {
		if month >= startMonth && (firstPaid == "" || month < firstPaid) {
			firstPaid = month
		}
	}

	if loan.PaymentsFrom != nil && len(*loan.PaymentsFrom) >= 7 {
		firstPaid = (*loan.PaymentsFrom)[:7]
	}

	principal := loan.OriginalBalance
	accrued := 0.0         // interest charged but not yet paid
	assumedInterest := 0.0 // of that, assumed paid before the first EMI
	prepaid := []prepaidPrincipal{}
	// charge adds interest over [from, to). A month's prepayments are already off
	// principal by then, so put each one back for the days before it was made.
	charge := func(from, to time.Time, daysInYear float64) {
		accrued += principal * interest(from, to, daysInYear)
		for _, p := range prepaid {
			until := p.day
			if until.After(to) {
				until = to
			}
			accrued += p.amount * interest(from, until, daysInYear)
		}
	}
	for m := startMonth; m <= endMonth; m = addMonthsToKey(m, 1) {
		month, _ := time.Parse("2006-01", m)
		next := month.AddDate(0, 1, 0)
		beforeEMI := anchored && m < firstDueMonth
		dueDay := next.AddDate(0, 0, -1).Format(time.DateOnly)

		extra, extraInterest, extraPrincipal := 0.0, 0.0, 0.0
		for _, p := range loan.Prepayments {
			day, err := time.Parse(time.DateOnly, p.Date)
			if err != nil || day.Format("2006-01") != m {
				continue
			}
			arrears := math.Min(p.Amount, accrued)
			reduces := math.Min(p.Amount-arrears, principal)
			accrued -= arrears
			principal -= reduces
			extra += p.Amount
			extraInterest += arrears
			extraPrincipal += reduces
			prepaid = append(prepaid, prepaidPrincipal{day, reduces})
		}
		if anchored {
			if beforeEMI {
				// Interest alone, charged on the same day of the month as the EMI will be.
				from, to := interestPeriod(loan, firstDue, m)
				if from.Before(start) {
					from = start
				}
				charge(from, to, 365)
			} else {
				due := monthlyDue(firstDue, m)
				dueDay = due.Format(time.DateOnly)
				from, to := interestPeriod(loan, firstDue, m)
				if from.Before(start) {
					charge(start, to, 365)
				} else {
					charge(from, to, to.Sub(from).Hours()/24*12)
				}
			}
		}

		// Money beyond the principal pays interest like any other payment.
		surplus := extra - extraInterest - extraPrincipal
		payment := loan.Payments[m] + surplus
		settled := loan.SettledOn != nil && m == (*loan.SettledOn)[:7]
		assumed := (firstPaid == "" || m < firstPaid) && (anchored || m != startMonth) && !(settled && dueDay > *loan.SettledOn)
		if assumed {
			scheduled := termOn(dueDay).Amount
			if beforeEMI {
				scheduled = accrued
			}
			payment = math.Min(scheduled+payment, principal+accrued)
		}

		if beforeEMI && assumed {
			assumedInterest += payment
		}
		if _, recorded := loan.Payments[m]; recorded && anchored && !assumed && m <= firstDueMonth {
			emi, slack := termOn(dueDay).Amount, interestSlack(principal, termOn(startDay).Rate)
			switch {
			case payment < emi && math.Abs(payment-accrued) <= slack:
				// The lender counted a day or two differently. None of it is principal.
				accrued = payment
			case m == firstDueMonth && assumedInterest > 0 && math.Abs(payment-emi-assumedInterest) <= slack:
				// The interest before the first EMI came with it, not in the months it was assumed.
				for i := range months {
					if months[i].Assumed {
						months[i].Payment -= months[i].Interest
						months[i].Interest = 0
					}
				}
				accrued += payment - emi
			}
		}
		toInterest := math.Max(math.Min(payment, accrued), 0)
		toPrincipal := math.Min(payment-toInterest, principal)
		accrued -= toInterest
		principal -= toPrincipal
		if settled {
			// The lender's word: whatever Pennywise still had is gone, not repaid.
			principal = 0
		}
		months = append(months, model.LoanMonth{
			Month:      m,
			Payment:    payment - surplus + extra,
			Interest:   toInterest + extraInterest,
			Principal:  toPrincipal + extraPrincipal,
			Balance:    principal,
			Assumed:    assumed,
			Prepayment: extra,
		})
		if settled {
			break
		}

		if !anchored {
			if m == startMonth {
				charge(start, next, 365)
			} else {
				charge(month, next, next.Sub(month).Hours()/24*12)
			}
		}
	}
	return months
}

// interestPeriod is the days the payment due in a month pays interest for: since
// the last EMI date, or the calendar month before.
func interestPeriod(loan model.LoanBalanceInput, firstDue time.Time, m string) (from, to time.Time) {
	if loan.InterestByMonth {
		to, _ = time.Parse("2006-01", m)
		return to.AddDate(0, -1, 0), to
	}
	return monthlyDue(firstDue, addMonthsToKey(m, -1)), monthlyDue(firstDue, m)
}

// interestSlack is how far a lender's interest before the first EMI may be from
// ours: three days of it. Lenders differ on which days count.
func interestSlack(principal, rate float64) float64 {
	return principal*rate/100/365*3 + 1
}

type prepaidPrincipal struct {
	day    time.Time
	amount float64
}

// monthlyDue is the EMI's due date in a month: the first EMI's day, or the last
// day of a shorter month.
func monthlyDue(first time.Time, month string) time.Time {
	m, _ := time.Parse("2006-01", month)
	last := m.AddDate(0, 1, -1)
	if first.Day() >= last.Day() {
		return last
	}
	return m.AddDate(0, 0, first.Day()-1)
}

// loanBalanceOn is the principal outstanding at the end of a day. loan must hold
// only the payments booked up to that day.
func loanBalanceOn(loan model.LoanBalanceInput, day time.Time) float64 {
	months := loanSchedule(loan, day.Format("2006-01"))
	if len(months) == 0 {
		return loan.OriginalBalance
	}
	last := months[len(months)-1]
	if loan.SettledOn != nil {
		return last.Balance
	}
	due := loan.StartDate
	if loan.FirstPayment != nil {
		due = *loan.FirstPayment
	}
	if first, err := time.Parse(time.DateOnly, due); err == nil && last.Assumed && monthlyDue(first, last.Month).After(day) {
		return math.Max(last.Balance+last.Principal-loan.Payments[last.Month]-last.Prepayment, 0)
	}
	return last.Balance
}
