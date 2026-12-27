package service

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

var ErrInvalidSettlement = errors.New("check the settlement date and amounts")

// Settle closes a loan on the lender's figures. A difference from the
// calculated balance is saved with the settlement and never blocks it.
func (s LoanLinks) Settle(ctx context.Context, settlement model.LoanSettlement) error {
	day, err := time.Parse(time.DateOnly, settlement.SettledOn)
	if err != nil || day.Year() < 1 || day.After(time.Now().AddDate(0, 0, 1)) {
		return ErrInvalidSettlement
	}
	for _, v := range []float64{settlement.Principal, settlement.Interest, settlement.Charges} {
		if v < 0 || v >= 1e12 || math.Round(v*100)/100 != v {
			return ErrInvalidSettlement
		}
	}
	settlement.Reference = strings.TrimSpace(settlement.Reference)
	if len(settlement.Reference) > 200 {
		return ErrInvalidSettlement
	}
	quote, err := loanQuote(ctx, s.Report, settlement.AccountID, settlement.SettledOn)
	if errors.Is(err, ErrInvalidPrepayment) {
		return ErrInvalidSettlement
	}
	if err != nil {
		return err
	}
	settlement.Calculated = quote.Balance
	op := operation(ctx, "SETTLE_LOAN")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.SaveSettlement(ctx, op, settlement) })
}

func (s LoanLinks) Reopen(ctx context.Context, account uuid.UUID) error {
	op := operation(ctx, "REOPEN_LOAN")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.ReopenLoan(ctx, op, account) })
}
