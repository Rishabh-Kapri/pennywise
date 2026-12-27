package service

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// PredictionFeedback tells the pipeline what the user decided about its
// predictions.
type PredictionFeedback struct {
	predictions repository.CipherPredictionRepository
	// broker queues learning. Nil when the job queue is off.
	broker job.Broker
}

// LearnFromTransaction queues a job to tell the lookup step what the user decided
// about this transaction's merchant. It runs after the user's change is saved,
// and a failure is only logged: the change stands either way.
func (s *PredictionFeedback) LearnFromTransaction(ctx context.Context, txn model.Transaction) {
	if s.broker == nil || txn.PayeeID == nil {
		return
	}
	category := txn.CategoryID
	if len(txn.CategoryParts) > 0 {
		category = nil // several categories teach none
	}
	payload, err := json.Marshal(model.TransactionLearnPayload{
		TransactionID: txn.ID,
		PayeeID:       *txn.PayeeID,
		CategoryID:    category,
		Confirmed:     true,
		Split:         len(txn.CategoryParts) > 0,
	})
	if err == nil {
		_, err = s.broker.Enqueue(ctx, model.JobTypeTransactionLearn, payload,
			job.WithQueue(model.QueuePennywise),
			job.WithBudgetID(new(utils.MustBudgetID(ctx))),
		)
	}
	if err != nil {
		logger.Logger(ctx).Warn("failed to queue alias confirmation", "txnId", txn.ID, "error", err)
	}
}

// learnFromEdit records on the pipeline's prediction what an edit says about it,
// and returns the transaction to learn from, or nil when there is nothing to
// learn.
//
// Two things teach the pipeline, and both end in the same learning call: a
// correction (the user changed payee or category) and a confirmation (the
// user approved the prediction as it stood). Learning only from corrections
// meant the common case -- "yes, that is right" -- taught nothing, so the
// same merchant went through the whole LLM fallback on every future email.
func (s *PredictionFeedback) learnFromEdit(
	ctx context.Context,
	budgetId uuid.UUID,
	oldTxn, newTxn *model.Transaction,
) (*model.Transaction, error) {
	mappingChanged := transactionMappingChanged(oldTxn, newTxn)
	confirmed := predictionConfirmed(oldTxn, newTxn)
	if s.predictions == nil || (!mappingChanged && !confirmed) {
		return nil, nil
	}

	prediction, err := s.predictions.GetByTransactionID(ctx, budgetId, oldTxn.ID)
	// No prediction means the transaction was not created by the pipeline, so
	// there is nothing to correct and nothing worth learning from -- a manually
	// entered row has no raw bank text to match future emails against.
	if errors.Is(err, repository.ErrNotFound) || (err == nil && prediction == nil) {
		return nil, nil
	}
	if err != nil {
		return nil, errs.Wrap(errs.CodeTransactionLookupFailed, "error getting cipher prediction", err)
	}

	// Only a real change is a correction. Approving an untouched prediction
	// confirms it, and marking that as user-corrected would poison the review
	// queue's accuracy signal.
	if mappingChanged {
		if err := s.predictions.MarkUserCorrected(
			ctx, budgetId, oldTxn.ID, newTxn.PayeeID, newTxn.CategoryID,
		); err != nil {
			return nil, errs.Wrap(errs.CodeTransactionUpdateFailed, "error updating cipher prediction correction", err)
		}
	} else if err := s.predictions.MarkReviewed(ctx, budgetId, oldTxn.ID); err != nil {
		// Approving it as it stood is a review too.
		return nil, errs.Wrap(errs.CodeTransactionUpdateFailed, "error marking cipher prediction reviewed", err)
	}
	logger.Logger(ctx).Info("learning from cipher prediction",
		"txnId", oldTxn.ID, "corrected", mappingChanged, "confirmed", confirmed)

	learningTxn := *newTxn
	// The update payload carries no raw bank text; the stored row does, and it
	// is what the learned rule matches on.
	learningTxn.RawBankText = oldTxn.RawBankText
	return &learningTxn, nil
}

// predictionConfirmed reports whether this update is the user approving a
// pending prediction. Approval is the only status transition that carries a
// judgement -- re-saving an already approved transaction says nothing new, so
// it must not re-trigger learning.
func predictionConfirmed(oldTxn, newTxn *model.Transaction) bool {
	if oldTxn == nil || newTxn == nil {
		return false
	}
	return oldTxn.Status == model.TransactionStatusUnapproved &&
		newTxn.Status == model.TransactionStatusApproved
}

func transactionMappingChanged(oldTxn, newTxn *model.Transaction) bool {
	if oldTxn == nil || newTxn == nil {
		return false
	}
	// A split doesn't say which one category the payee belongs to.
	categoryChanged := len(newTxn.CategoryParts) == 0 && !equalPtr(oldTxn.CategoryID, newTxn.CategoryID)
	return categoryChanged || !equalPtr(oldTxn.PayeeID, newTxn.PayeeID)
}

func equalPtr[T comparable](a, b *T) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}
