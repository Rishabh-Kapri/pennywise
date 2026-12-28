package service

import (
	"math"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// loanState is a loan from its next EMI on.
type loanState struct {
	model.LoanOutlook
	next       string // the month of the next EMI
	terms      []model.LoanTerm
	categoryID *uuid.UUID
}

func (l loanState) term(month string) model.LoanTerm {
	var current model.LoanTerm
	for i, t := range l.terms {
		if i == 0 || t.EffectiveOn <= monthEnd(month) {
			current = t
		}
	}
	return current
}

// payoff is the month the loan ends when extra is added to every EMI, or ""
// when the payments don't cover the interest.
func (l loanState) payoff(extra float64) string {
	balance, month := l.Balance, l.next
	for range 720 {
		if balance < 1 {
			return addMonthsToKey(month, -1)
		}
		t := l.term(month)
		interest := balance * t.Rate / 1200
		if t.Amount+extra <= interest {
			return ""
		}
		balance += interest - t.Amount - extra
		month = addMonthsToKey(month, 1)
	}
	return ""
}

// extraFor is the least added to every EMI that ends the loan by a month.
func (l loanState) extraFor(deadline string) float64 {
	by := func(extra float64) bool {
		end := l.payoff(extra)
		return end != "" && end <= deadline
	}
	if l.Balance < 1 || by(0) {
		return 0
	}
	low, high := 0., math.Ceil(l.Balance*1.1)
	if !by(high) {
		return high
	}
	for high-low > 1 {
		if mid := math.Floor((low + high) / 2); by(mid) {
			high = mid
		} else {
			low = mid
		}
	}
	return high
}

func newLoanState(loan model.LoanBalanceInput, name, month string, category *uuid.UUID) loanState {
	l := loanState{next: month, categoryID: category}
	l.ID, l.Name, l.Balance = loan.AccountID, name, loan.OriginalBalance
	l.terms = append([]model.LoanTerm{{EffectiveOn: loan.StartDate, Amount: loan.MonthlyPayment, Rate: loan.InterestRate}}, loan.Terms...)
	if months := loanSchedule(loan, month); len(months) > 0 {
		last := months[len(months)-1]
		l.Balance = paise(last.Balance)
		// Nothing is due in the month the money is lent.
		if last.Payment > last.Prepayment || last.Month == loan.StartDate[:7] && (loan.FirstPayment == nil || (*loan.FirstPayment)[:7] > last.Month) {
			l.next = addMonthsToKey(month, 1)
		}
	}
	l.EMI = l.term(l.next).Amount
	l.Payoff = l.payoff(0)
	return l
}
