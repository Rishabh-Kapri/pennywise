package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// TransactionDeletion soft-deletes transactions, with a transfer's other half
// and the pipeline's predictions.
type TransactionDeletion struct {
	store    transactionStore
	feedback *PredictionFeedback
	tx       repository.DBTxn
}

func (s *TransactionDeletion) DeleteById(ctx context.Context, id uuid.UUID, ifMatch *int64) error {
	txCtx, txCancel := context.WithTimeout(ctx, 30*time.Second)
	defer txCancel()

	budgetId := utils.MustBudgetID(ctx)
	logger.Logger(ctx).Info("deleting transaction", "id", id)

	err := write(txCtx, s.tx, "DELETE_TRANSACTION", func(txCtx context.Context) error {
		foundTxn, err := s.store.lock(txCtx, budgetId, id, ifMatch)
		if err != nil {
			return err
		}
		logger.Logger(txCtx).Debug("found transaction for delete", "txn", foundTxn.String())

		return s.deleteFound(txCtx, budgetId, foundTxn)
	})
	if err == nil {
		s.feedback.receipts.Changed(ctx, id)
		s.feedback.rememberPayments(ctx, id)
	}
	return err
}

// BulkDelete soft-deletes ids together, or none of them, and returns how many
// it deleted. An id that's already gone is skipped: picking both legs of a
// transfer is normal, and deleting one removes the other.
//
// versions holds the version of each id the caller saw. All of them are
// checked before anything is deleted, because deleting one leg of a transfer
// bumps the other's version. Older apps send none, which skips the check.
func (s *TransactionDeletion) BulkDelete(ctx context.Context, ids []uuid.UUID, versions map[uuid.UUID]int64) (int, error) {
	txCtx, txCancel := context.WithTimeout(ctx, 2*time.Minute)
	defer txCancel()

	budgetId := utils.MustBudgetID(ctx)
	logger.Logger(ctx).Info("bulk deleting transactions", "count", len(ids))

	deleted := 0
	err := write(txCtx, s.tx, "BULK_DELETE", func(txCtx context.Context) error {
		deleted = 0 // the transaction may run again
		for _, id := range lockOrder(versions) {
			version := versions[id]
			if err := s.store.lockRow(txCtx, budgetId, id, &version); err != nil && !errors.Is(err, repository.ErrNotFound) {
				return err
			}
		}
		for _, id := range ids {
			found, err := s.store.lock(txCtx, budgetId, id, nil)
			if errors.Is(err, repository.ErrNotFound) {
				// Already gone, e.g. the other half of a transfer deleted
				// earlier in this loop.
				continue
			}
			if err != nil {
				return err
			}
			if err := s.deleteFound(txCtx, budgetId, found); err != nil {
				return err
			}
			deleted++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	s.feedback.receipts.Changed(ctx, ids...)
	s.feedback.rememberPayments(ctx, ids...)
	return deleted, nil
}

// deleteFound soft-deletes the transaction, and its other half if it's a transfer.
func (s *TransactionDeletion) deleteFound(ctx context.Context, budgetId uuid.UUID, txn *model.Transaction) error {
	if err := s.store.lockTransferAccounts(ctx, budgetId, txn.AccountID, txn.TransferAccountID); err != nil {
		return err
	}
	if txn.TransferTransactionID != nil {
		if err := s.deleteOtherHalf(ctx, budgetId, *txn.TransferTransactionID); err != nil {
			return err
		}
	}
	if err := s.store.DeleteById(ctx, budgetId, txn.ID); err != nil {
		return errs.Wrap(errs.CodeTransactionDeleteFailed, "error deleting transaction", err)
	}
	return s.deleteCipherPrediction(ctx, budgetId, txn.ID)
}

// deleteOtherHalf deletes the other half of a transfer, and its prediction.
// A half that is already gone is left alone.
func (s *TransactionDeletion) deleteOtherHalf(ctx context.Context, budgetId, id uuid.UUID) error {
	err := s.store.DeleteById(ctx, budgetId, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return errs.Wrap(errs.CodeTransactionDeleteFailed, "error deleting transfer transaction", err)
	}
	return s.deleteCipherPrediction(ctx, budgetId, id)
}

// deleteCipherPrediction deletes a deleted transaction's prediction, which
// would otherwise stay live, pointing at a deleted row.
func (s *TransactionDeletion) deleteCipherPrediction(ctx context.Context, budgetId, txnId uuid.UUID) error {
	if s.feedback.predictions == nil {
		return nil
	}
	if err := s.feedback.predictions.DeleteByTransactionID(ctx, budgetId, txnId); err != nil {
		return errs.Wrap(errs.CodeTransactionDeleteFailed, "error deleting cipher prediction", err)
	}
	return nil
}
