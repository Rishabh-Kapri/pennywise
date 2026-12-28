package service

import (
	"context"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// MessageLearning records sources and forwards confirmed choices to cipher.
type MessageLearning struct {
	sources repository.TransactionSourceRepository
	broker  job.Broker
}

// LearnTransaction may run again for a message saved before the worker restarted.
func (s *MessageLearning) LearnTransaction(ctx context.Context, p model.TransactionLearnPayload) error {
	budgetID := utils.MustBudgetID(ctx)
	// Creating the transaction saves its source now. Jobs queued before that
	// still carry it, and saving it twice changes nothing.
	if p.Source != nil && p.Source.Kind != "" {
		if _, err := s.sources.RecordFromPipeline(ctx, budgetID, p.TransactionID, *p.Source); err != nil {
			return errs.Wrap(errs.CodeTransactionLearnFailed, "save the transaction's source", err)
		}
	}
	if !p.Confirmed {
		return nil // a guess nobody looked at teaches nothing
	}
	if err := queuePaymentMemory(ctx, s.broker, model.PaymentRememberPayload{TransactionIDs: []uuid.UUID{p.TransactionID}}); err != nil {
		return errs.Wrap(errs.CodeTransactionLearnFailed, "queue remembering the transaction", err)
	}
	return nil
}
