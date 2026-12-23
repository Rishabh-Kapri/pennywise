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

var ErrInvalidEMI = errors.New("an EMI needs 1 to 120 months, a monthly amount and the first instalment's date")

// EMIPlans keep a converted card purchase, its credit and its instalments
// together. They never create or remove a transaction.
type EMIPlans struct {
	Repo  repository.EMIPlanRepository
	Audit repository.AuditedTxn
}

func (s EMIPlans) List(ctx context.Context, transaction *uuid.UUID) ([]model.EMIPlan, error) {
	budget := utils.MustBudgetID(ctx)
	if err := s.Repo.MatchInstalments(ctx, budget); err != nil {
		return nil, err
	}
	return s.Repo.EMIPlans(ctx, budget, transaction, dayFrom(0))
}

func (s EMIPlans) Save(ctx context.Context, in model.EMIPlanInput) error {
	day, err := time.Parse(time.DateOnly, in.FirstDate)
	if err != nil || day.Year() < 2000 || in.Months < 1 || in.Months > 120 || !validMoney(in.Instalment) {
		return ErrInvalidEMI
	}
	op := operation(ctx, "SAVE_EMI")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.SaveEMIPlan(ctx, op, in) })
}

func (s EMIPlans) Delete(ctx context.Context, id uuid.UUID) error {
	op := operation(ctx, "REMOVE_EMI")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.DeleteEMIPlan(ctx, op, id) })
}

func (s EMIPlans) SetCredit(ctx context.Context, id uuid.UUID, credit *uuid.UUID, useCategory bool) error {
	op := operation(ctx, "SET_EMI_CREDIT")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.SetCredit(ctx, op, id, credit, useCategory) })
}

func (s EMIPlans) SetInstalment(ctx context.Context, id, transaction uuid.UUID, linked bool) error {
	op := operation(ctx, "SET_EMI_INSTALMENT")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.SetInstalment(ctx, op, id, transaction, linked) })
}

// postedEMI reports a statement line of a purchase whose conversion credit is
// in the ledger. Its instalments are the spending then, so they're matched
// like any other line instead of being set aside.
func postedEMI(r model.StatementRow, plans []model.PostedEMI) bool {
	if r.EMI == nil || r.EMIOverride != nil {
		return false
	}
	for _, p := range plans {
		switch r.EMI.Part {
		case emiPartConversion:
			if math.Abs(r.Amount-p.Purchase) < 1 {
				return true
			}
		case emiPartPrincipal:
			if r.Amount <= p.Instalment {
				return true
			}
		case emiPartInstalment:
			if math.Abs(r.Amount-p.Instalment) < 1 {
				return true
			}
		}
	}
	return false
}
