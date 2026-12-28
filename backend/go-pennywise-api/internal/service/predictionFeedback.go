package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// PredictionFeedback tells the pipeline what the user decided about its
// predictions.
type PredictionFeedback struct {
	predictions repository.CipherPredictionRepository
	// broker queues learning. Nil when the job queue is off.
	broker   job.Broker
	receipts ReceiptMemory
}

// LearnFromTransaction has cipher remember a payment after a person confirms it.
func (s *PredictionFeedback) LearnFromTransaction(ctx context.Context, txn model.Transaction) {
	s.rememberPayments(ctx, txn.ID)
}

// learnFromEdit records what the user's edit says about the prediction.
// Payment memory is refreshed separately after the update commits.
func (s *PredictionFeedback) learnFromEdit(
	ctx context.Context,
	budgetId uuid.UUID,
	oldTxn, newTxn *model.Transaction,
) error {
	mappingChanged := transactionMappingChanged(oldTxn, newTxn)
	confirmed := predictionConfirmed(oldTxn, newTxn)
	if s.predictions == nil || (!mappingChanged && !confirmed) {
		return nil
	}

	prediction, err := s.predictions.GetByTransactionID(ctx, budgetId, oldTxn.ID)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && prediction == nil) {
		return nil
	}
	if err != nil {
		return errs.Wrap(errs.CodeTransactionLookupFailed, "error getting cipher prediction", err)
	}

	// Only a real change is a correction. Approving an untouched prediction
	// confirms it, and marking that as user-corrected would poison the review
	// queue's accuracy signal.
	if mappingChanged {
		if err := s.predictions.MarkUserCorrected(
			ctx, budgetId, oldTxn.ID, newTxn.PayeeID, newTxn.CategoryID,
		); err != nil {
			return errs.Wrap(errs.CodeTransactionUpdateFailed, "error updating cipher prediction correction", err)
		}
	} else if err := s.predictions.MarkReviewed(ctx, budgetId, oldTxn.ID); err != nil {
		// Approving it as it stood is a review too.
		return errs.Wrap(errs.CodeTransactionUpdateFailed, "error marking cipher prediction reviewed", err)
	}
	logger.Logger(ctx).Info("learning from cipher prediction",
		"txnId", oldTxn.ID, "corrected", mappingChanged, "confirmed", confirmed)

	return nil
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
