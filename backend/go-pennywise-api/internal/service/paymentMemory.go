package service

import (
	"context"
	"encoding/json"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

// queuePaymentMemory has cipher bring what it remembers of the payments'
// merchants up to date. Call it once a change is saved.
func queuePaymentMemory(ctx context.Context, broker job.Broker, p model.PaymentRememberPayload) error {
	if broker == nil || len(p.TransactionIDs) == 0 {
		return nil
	}
	budgetID := utils.MustBudgetID(ctx)
	body, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = broker.Enqueue(ctx, model.JobTypePaymentRemember, body, job.WithQueue(model.QueueCipher), job.WithBudgetID(&budgetID))
	return err
}

// rememberPayments is for payments a person confirmed, refiled or deleted. A
// failure is only logged: their change stands either way.
func (s *transactionService) rememberPayments(ctx context.Context, ids ...uuid.UUID) {
	if err := queuePaymentMemory(ctx, s.jobBroker, model.PaymentRememberPayload{TransactionIDs: ids}); err != nil {
		logger.Logger(ctx).Warn("couldn't queue remembering payments", "count", len(ids), "error", err)
	}
}

// refiled reports whether an update changes what a payment says about its
// merchant: who it is, where it belongs, or that a person confirmed it.
func refiled(before, after *model.Transaction) bool {
	return transactionMappingChanged(before, after) || predictionConfirmed(before, after) ||
		(len(before.CategoryParts) > 0) != (len(after.CategoryParts) > 0)
}
