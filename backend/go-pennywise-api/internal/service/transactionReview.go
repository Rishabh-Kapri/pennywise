package service

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// TransactionReview moves transactions through approval.
type TransactionReview struct {
	rules    transactionRules
	store    transactionStore
	feedback *PredictionFeedback
	tx       repository.DBTxn
}

// UpdateStatus moves a transaction through review (model.TransactionStatus
// .CanMoveTo). Asking for the status it already has does nothing, so approving
// twice can't teach the pipeline twice. A transfer's other half moves with it.
// Returns the version after the write.
func (s *TransactionReview) UpdateStatus(ctx context.Context, id uuid.UUID, status model.TransactionStatus, ifMatch *int64) (int64, error) {
	version, err := s.updateStatus(ctx, id, status, ifMatch, func(id uuid.UUID) { s.feedback.rememberPayments(ctx, id) })
	if err == nil {
		s.feedback.receipts.Changed(ctx, id)
	}
	return version, err
}

// BulkApprove validates all selected versions before a transfer approval changes its partner.
// Learning is queued only after the whole batch commits.
func (s *TransactionReview) BulkApprove(ctx context.Context, versions map[uuid.UUID]int64) error {
	budget := utils.MustBudgetID(ctx)
	ids := slices.SortedFunc(maps.Keys(versions), func(a, b uuid.UUID) int {
		return strings.Compare(a.String(), b.String())
	})
	var pending []uuid.UUID
	err := write(ctx, s.tx, "BULK_APPROVE", func(ctx context.Context) error {
		pending = pending[:0] // the transaction may run again
		for _, id := range ids {
			v := versions[id]
			if err := s.store.lockRow(ctx, budget, id, &v); err != nil {
				return err
			}
		}
		for _, id := range ids {
			if _, err := s.updateStatus(ctx, id, model.TransactionStatusApproved, nil, func(id uuid.UUID) { pending = append(pending, id) }); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		s.feedback.rememberPayments(ctx, pending...)
		s.feedback.receipts.Changed(ctx, ids...)
	}
	return err
}

func (s *TransactionReview) updateStatus(
	ctx context.Context,
	id uuid.UUID,
	status model.TransactionStatus,
	ifMatch *int64,
	queue func(uuid.UUID),
) (int64, error) {
	txCtx, txCancel := context.WithTimeout(ctx, 30*time.Second)
	defer txCancel()
	budgetId := utils.MustBudgetID(ctx)
	logger.Logger(txCtx).Info("updating transaction status", "id", id, "status", status)

	if !status.Valid() {
		return 0, errs.New(errs.CodeInvalidArgument, "unknown transaction status %q", status)
	}

	var version int64
	learn := false
	err := write(txCtx, s.tx, "UPDATE_STATUS", func(txCtx context.Context) (err error) {
		current, err := s.store.lock(txCtx, budgetId, id, ifMatch)
		if err != nil {
			return err
		}
		defer func() {
			if err == nil {
				version, err = s.store.currentVersion(txCtx, budgetId, id)
			}
		}()
		learn = false
		if current.Status == status {
			return nil
		}
		if !current.Status.CanMoveTo(status) {
			return errs.New(errs.CodeTransactionInvalidStatus,
				"a %s transaction can't be marked %s", current.Status, status)
		}
		if status == model.TransactionStatusApproved {
			if learn, err = s.approvalLearns(txCtx, budgetId, current); err != nil {
				return err
			}
		}

		if err := s.store.lockTransferAccounts(txCtx, budgetId, current.AccountID, current.TransferAccountID); err != nil {
			return err
		}
		restored := *current
		restored.Status = status
		if err := s.rules.checkOpen(txCtx, budgetId, current, restored); err != nil {
			return err
		}
		moved, err := s.store.TransitionStatus(txCtx, budgetId, id, current.Status, status)
		if err != nil {
			return errs.Wrap(errs.CodeTransactionUpdateFailed, "error updating transaction status", err)
		}
		if !moved {
			return errs.New(errs.CodeTransactionInvalidStatus, "the transaction changed; reload and try again")
		}

		// Both halves of a transfer are one payment, so they share a status.
		// If the other half drifted, roll back instead of changing only one balance.
		if current.TransferTransactionID != nil {
			changed, err := s.store.TransitionStatus(txCtx, budgetId, *current.TransferTransactionID, current.Status, status)
			if err != nil {
				return errs.Wrap(errs.CodeTransactionUpdateFailed, "error updating transfer counterpart status", err)
			}
			if !changed {
				return errs.New(errs.CodeTransactionInvalidStatus, "transfer counterpart is missing or has a different status")
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}

	if learn {
		queue(id)
	}
	return version, nil
}

// approvalLearns checks a transaction can be approved and reports whether the
// approval should teach the pipeline: only a transaction the pipeline predicted
// does, and it needs a payee, a category and its bank text to learn from.
func (s *TransactionReview) approvalLearns(ctx context.Context, budgetId uuid.UUID, txn *model.Transaction) (bool, error) {
	if s.feedback.predictions == nil {
		return false, errs.New(errs.CodeInternalError, "cipher prediction repository is not configured")
	}
	prediction, err := s.feedback.predictions.GetByTransactionID(ctx, budgetId, txn.ID)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && prediction == nil) {
		return false, nil
	}
	if err != nil {
		return false, errs.Wrap(errs.CodeTransactionLookupFailed, "error getting cipher prediction", err)
	}
	if txn.PayeeID == nil {
		return false, errs.New(errs.CodeInvalidArgument, "payee is required to approve transaction")
	}
	if txn.CategoryID == nil {
		if txn.AccountID == nil {
			return false, errs.New(errs.CodeInvalidArgument, "account is required to approve transaction")
		}
		parties, err := s.rules.loadDependencies(ctx, budgetId, *txn)
		if err != nil {
			return false, err
		}
		if categoryRestriction(*parties.account, parties.transferAccount) == nil {
			return false, errs.New(errs.CodeInvalidArgument, "category is required to approve transaction")
		}
		// A transfer or tracking entry without a category has nothing to teach.
		return false, nil
	}
	if txn.RawBankText == nil || strings.TrimSpace(*txn.RawBankText) == "" {
		return false, errs.New(errs.CodeInvalidArgument, "raw bank text is required to approve transaction")
	}
	return true, nil
}
