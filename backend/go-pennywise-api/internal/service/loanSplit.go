package service

import (
	"context"
	"errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
	"math"
	"time"
)

type LoanLinks struct {
	Repo  repository.LoanLinksRepository
	Audit repository.AuditedTxn
}

func (s LoanLinks) List(ctx context.Context) (model.LoanLinks, error) {
	return s.Repo.Links(ctx, utils.MustBudgetID(ctx))
}

var ErrInvalidSplit = errors.New("check the effective date, loan amounts and rates")

func (s LoanLinks) Save(ctx context.Context, split model.LoanSplit) error {
	day, err := time.Parse(time.DateOnly, split.EffectiveOn)
	if err != nil || day.Year() < 1 || len(split.Parts) < 2 || len(split.Parts) > 20 || (split.PaymentID == nil) != (split.PaymentVersion == 0) {
		return ErrInvalidSplit
	}
	seen := map[uuid.UUID]bool{}
	positive := false
	for _, p := range split.Parts {
		if seen[p.AccountID] || p.AccountID == uuid.Nil || p.Amount < 0 || p.Amount >= 1e10 || math.Round(p.Amount*100)/100 != p.Amount || p.Rate < 0 || p.Rate >= 1000 || math.Round(p.Rate*1000)/1000 != p.Rate {
			return ErrInvalidSplit
		}
		seen[p.AccountID] = true
		positive = positive || p.Amount > 0
	}
	if !positive || !seen[split.SourceID] {
		return ErrInvalidSplit
	}
	kind := "SET_LOAN_SPLIT"
	if split.PaymentID != nil {
		kind = "ALLOCATE_LOAN_PAYMENT"
	}
	op := operation(ctx, kind)
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.SaveSplit(ctx, op, split) })
}
