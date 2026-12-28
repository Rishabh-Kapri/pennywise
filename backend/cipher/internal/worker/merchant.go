package worker

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/google/uuid"
)

// MerchantMemory is the part of memory.Merchants the worker uses.
type MerchantMemory interface {
	Remember(ctx context.Context, budgetID uuid.UUID, ids []uuid.UUID) error
}

// paymentRemember handles model.JobTypePaymentRemember.
func paymentRemember(merchants MerchantMemory) jobrunner.HandlerFunc {
	return jobrunner.ForBudget(func(ctx context.Context, _ *job.Job, budgetID uuid.UUID, p model.PaymentRememberPayload) (any, error) {
		if len(p.TransactionIDs) == 0 {
			return nil, nil
		}
		return nil, merchants.Remember(ctx, budgetID, p.TransactionIDs)
	})
}
