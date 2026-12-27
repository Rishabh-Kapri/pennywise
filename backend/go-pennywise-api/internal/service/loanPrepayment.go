package service

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

var ErrInvalidPrepayment = errors.New("check the prepaid amount, and use a new EMI that starts after the payment")

// LoanPrepayments are payments that reduce a loan's principal early.
type LoanPrepayments struct {
	Repo   repository.LoanLinksRepository
	Audit  repository.AuditedTxn
	Report repository.ReportRepository
}

func (s LoanPrepayments) Postings(ctx context.Context, account uuid.UUID) ([]model.LoanPosting, error) {
	return s.Repo.Postings(ctx, utils.MustBudgetID(ctx), account)
}

// Quote returns the principal just before a day, the terms on it and the next
// EMI date after it. Clients suggest a lower EMI from these: with the same rate
// and end date, the EMI falls in proportion to the principal.
func (s LoanPrepayments) Quote(ctx context.Context, account uuid.UUID, on string) (*model.LoanQuote, error) {
	return loanQuote(ctx, s.Report, account, on)
}

func loanQuote(
	ctx context.Context,
	reports repository.ReportRepository,
	account uuid.UUID,
	on string,
) (*model.LoanQuote, error) {
	day, err := time.Parse(time.DateOnly, on)
	if err != nil || day.Year() < 1 {
		return nil, ErrInvalidPrepayment
	}
	load := func(end time.Time) (*model.LoanBalanceInput, error) {
		loans, err := reports.GetLoanBalanceInputs(ctx, model.ReportParams{
			BudgetID: utils.MustBudgetID(ctx), End: end.Format(time.DateOnly), AccountIDs: []uuid.UUID{account},
		})
		if err != nil {
			return nil, err
		}
		if len(loans) != 1 {
			return nil, ErrInvalidPrepayment
		}
		return &loans[0], nil
	}
	before, err := load(day)
	if err != nil {
		return nil, err
	}
	upTo, err := load(day.AddDate(0, 0, 1))
	if err != nil {
		return nil, err
	}
	quote := &model.LoanQuote{
		Balance: math.Round(loanBalanceOn(*before, day.AddDate(0, 0, -1))*100) / 100,
		EMI:     upTo.MonthlyPayment, Rate: upTo.InterestRate, NextDue: nextDue(*upTo, day),
	}
	if n := len(upTo.Terms); n > 0 {
		quote.EMI, quote.Rate = upTo.Terms[n-1].Amount, upTo.Terms[n-1].Rate
	}
	return quote, nil
}

// nextDue is the first EMI date after a day. Without a first EMI date, EMIs
// fall on the day of the month the loan started.
func nextDue(loan model.LoanBalanceInput, day time.Time) string {
	first, err := time.Parse(time.DateOnly, loan.StartDate)
	if loan.FirstPayment != nil {
		if due, dueErr := time.Parse(time.DateOnly, *loan.FirstPayment); dueErr == nil {
			first, err = due, nil
		}
	}
	if err != nil {
		return day.AddDate(0, 1, 0).Format(time.DateOnly)
	}
	if day.Before(first) {
		return first.Format(time.DateOnly)
	}
	month := day.Format("2006-01")
	due := monthlyDue(first, month)
	if !due.After(day) {
		due = monthlyDue(first, addMonthsToKey(month, 1))
	}
	return due.Format(time.DateOnly)
}

func (s LoanPrepayments) Save(ctx context.Context, p model.LoanPrepayment) error {
	money := func(v float64) bool { return v > 0 && v < 1e10 && math.Round(v*100)/100 == v }
	if p.Version < 1 || (p.Amount != nil && !money(*p.Amount)) || len(p.Parts) == 1 || len(p.Parts) > 20 {
		return ErrInvalidPrepayment
	}
	switch p.Effect {
	case "term":
		p.EMI, p.EMIFrom = 0, ""
	case "emi":
		if from, err := time.Parse(time.DateOnly, p.EMIFrom); err != nil || from.Year() < 1 || !money(p.EMI) {
			return ErrInvalidPrepayment
		}
	default:
		return ErrInvalidPrepayment
	}
	if len(p.Parts) > 0 {
		if seen, _, ok := checkParts(p.Parts); !ok || !seen[p.AccountID] {
			return ErrInvalidPrepayment
		}
	}
	op := operation(ctx, "SET_LOAN_PREPAYMENT")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.SavePrepayment(ctx, op, p) })
}

func (s LoanPrepayments) Remove(ctx context.Context, account, payment uuid.UUID) error {
	op := operation(ctx, "REMOVE_LOAN_PREPAYMENT")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.RemovePrepayment(ctx, op, account, payment) })
}
