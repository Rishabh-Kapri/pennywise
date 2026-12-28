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

type LoanLinks struct {
	Repo   repository.LoanLinksRepository
	Audit  repository.AuditedTxn
	Report repository.ReportRepository
}

func (s LoanLinks) List(ctx context.Context) (model.LoanLinks, error) {
	b := utils.MustBudgetID(ctx)
	links, err := s.Repo.Links(ctx, b)
	if err != nil {
		return links, err
	}
	links.Reviews = []model.LoanReview{}
	seen := map[uuid.UUID]bool{}
	ids := []uuid.UUID{}
	last := ""
	for _, p := range links.Payments {
		if !p.Review {
			continue
		}
		last = max(last, p.Date)
		for _, x := range p.Parts {
			if !seen[x.AccountID] {
				seen[x.AccountID] = true
				ids = append(ids, x.AccountID)
			}
		}
	}
	if len(ids) == 0 {
		return links, nil
	}
	loans, err := s.Report.GetLoanBalanceInputs(ctx, model.ReportParams{BudgetID: b, End: last, AccountIDs: ids})
	if err != nil {
		return links, err
	}
	links.Reviews = loanReviews(links, loans)
	return links, nil
}

var ErrInvalidSplit = errors.New("check the effective date, loan amounts and rates")

func (s LoanLinks) Save(ctx context.Context, split model.LoanSplit) error {
	day, err := time.Parse(time.DateOnly, split.EffectiveOn)
	if err != nil || day.Year() < 1 || len(split.Parts) < 1 || len(split.Parts) > 20 || (split.PaymentID == nil) != (split.PaymentVersion == 0) {
		return ErrInvalidSplit
	}
	if split.Kind == "" {
		split.Kind = "terms"
	}
	single := len(split.Parts) == 1
	switch split.Kind {
	case "terms":
		if single && split.PaymentID != nil {
			return ErrInvalidSplit
		}
	case "link", "unlink":
		if single || split.PaymentID != nil {
			return ErrInvalidSplit
		}
	case "removed":
		if !single || split.PaymentID != nil {
			return ErrInvalidSplit
		}
	default:
		return ErrInvalidSplit
	}
	seen, positive, ok := checkParts(split.Parts)
	if !ok {
		return ErrInvalidSplit
	}
	if (!positive && !single && split.Kind == "terms") || !seen[split.SourceID] {
		return ErrInvalidSplit
	}
	kind := "SET_LOAN_SPLIT"
	switch {
	case split.PaymentID != nil:
		kind = "ALLOCATE_LOAN_PAYMENT"
	case split.Kind == "link":
		kind = "LINK_LOANS"
	case split.Kind == "unlink":
		kind = "UNLINK_LOANS"
	case single:
		kind = "SET_LOAN_TERMS"
	}
	op := operation(ctx, kind)
	return s.Audit.Do(ctx, op, func(ctx context.Context) error {
		_, err := s.Repo.SaveSplit(ctx, op, split)
		return err
	})
}

func checkParts(parts []model.LoanPart) (seen map[uuid.UUID]bool, positive, ok bool) {
	seen = map[uuid.UUID]bool{}
	for _, p := range parts {
		if seen[p.AccountID] || p.AccountID == uuid.Nil || p.Amount < 0 || p.Amount >= 1e10 || math.Round(p.Amount*100)/100 != p.Amount || p.Rate < 0 || p.Rate >= 1000 || math.Round(p.Rate*1000)/1000 != p.Rate {
			return nil, false, false
		}
		seen[p.AccountID] = true
		positive = positive || p.Amount > 0
	}
	return seen, positive, true
}

// Checks compares each lender balance with the one calculated for that day.
func (s LoanLinks) Checks(ctx context.Context, account uuid.UUID) ([]model.LoanBalanceCheck, error) {
	b := utils.MustBudgetID(ctx)
	checks, err := s.Repo.BalanceChecks(ctx, b, account)
	if err != nil {
		return nil, err
	}
	for i := range checks {
		day, err := time.Parse(time.DateOnly, checks[i].AsOf)
		if err != nil {
			return nil, err
		}
		loans, err := s.Report.GetLoanBalanceInputs(ctx, model.ReportParams{BudgetID: b, End: day.AddDate(0, 0, 1).Format(time.DateOnly), AccountIDs: []uuid.UUID{account}})
		if err != nil {
			return nil, err
		}
		if len(loans) == 1 {
			checks[i].Calculated = math.Round(loanBalanceOn(loans[0], day)*100) / 100
			loans[0].InterestByMonth = !loans[0].InterestByMonth
			checks[i].OtherCycle = math.Round(loanBalanceOn(loans[0], day)*100) / 100
		}
	}
	return checks, nil
}

func (s LoanLinks) SaveCheck(ctx context.Context, account uuid.UUID, asOf string, outstanding *float64) error {
	day, err := time.Parse(time.DateOnly, asOf)
	if err != nil || day.Year() < 1 || day.After(time.Now().AddDate(0, 0, 1)) ||
		(outstanding != nil && (*outstanding < 0 || *outstanding >= 1e12 || math.Round(*outstanding*100)/100 != *outstanding)) {
		return ErrInvalidSplit
	}
	op := operation(ctx, "SET_LOAN_CHECK")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error {
		return s.Repo.SaveBalanceCheck(ctx, op, account, asOf, outstanding)
	})
}
