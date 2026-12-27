package worker

import (
	"context"
	"encoding/json"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/memory"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/google/uuid"
)

// MerchantMemory is the part of memory.Merchants the worker uses.
type MerchantMemory interface {
	Remember(ctx context.Context, budgetID uuid.UUID, ids []uuid.UUID) error
	Backfill(ctx context.Context, budgetID uuid.UUID, ids []uuid.UUID, dry bool) (memory.Catchup, error)
}

// paymentRemember handles model.JobTypePaymentRemember.
func paymentRemember(merchants MerchantMemory) jobrunner.HandlerFunc {
	return func(ctx context.Context, j *job.Job) (json.RawMessage, error) {
		ctx, budgetID, err := jobrunner.BudgetContext(ctx, j)
		if err != nil {
			return nil, err
		}
		p, err := jobrunner.DecodePayload[model.PaymentRememberPayload](j)
		if err != nil || len(p.TransactionIDs) == 0 {
			return nil, err
		}
		if p.Past {
			_, err = merchants.Backfill(ctx, budgetID, p.TransactionIDs, false)
			return nil, err
		}
		return nil, merchants.Remember(ctx, budgetID, p.TransactionIDs)
	}
}
