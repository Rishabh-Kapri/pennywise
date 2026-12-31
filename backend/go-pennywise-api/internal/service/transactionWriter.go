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

// TransactionWriter creates and edits transactions.
type TransactionWriter struct {
	store     transactionStore
	rules     transactionRules
	transfers transferPairs
	feedback  *PredictionFeedback
	locations *TransactionLocations
	tx        repository.DBTxn
}

// ValidateBooking checks an unsplit recurring payment without booking it. It is
// ErrAccountClosed only when nothing else is wrong.
func (s *TransactionWriter) ValidateBooking(ctx context.Context, txn model.Transaction) error {
	budgetID := utils.MustBudgetID(ctx)
	if err := validateTransactionPayload(txn, budgetID); err != nil {
		return err
	}
	parties, err := s.rules.loadDependencies(ctx, budgetID, txn)
	if err != nil {
		return err
	}
	if err := s.rules.checkTransaction(ctx, budgetID, txn, parties); err != nil {
		return err
	}
	for _, account := range []*model.Account{parties.account, parties.transferAccount} {
		if account != nil && account.Closed {
			return accountClosed(*account)
		}
	}
	return nil
}

func (s *TransactionWriter) Create(ctx context.Context, txn model.Transaction) ([]model.Transaction, error) {
	txCtx, txCancel := context.WithTimeout(ctx, 30*time.Second)
	defer txCancel()

	budgetID := utils.MustBudgetID(txCtx)
	txn.BudgetID = budgetID
	if err := validateTransactionPayload(txn, budgetID); err != nil {
		return nil, err
	}

	s.locations.enrich(txCtx, &txn)

	return s.CreateInTx(txCtx, txn)
}

// CreateInTx creates txn without location enrichment, inside the transaction
// carried in ctx or a new one.
func (s *TransactionWriter) CreateInTx(
	ctx context.Context,
	txn model.Transaction,
) ([]model.Transaction, error) {
	created, _, err := s.create(ctx, "CREATE_TRANSACTION", txn, false)
	if err != nil {
		return nil, err
	}
	return []model.Transaction{*created}, nil
}

// CreateDeduped behaves like CreateInTx, but when a transaction with
// the same (budget_id, dedupe_hash) already exists it returns the existing row
// with created=false instead of failing — and skips budget side effects, which
// already ran when the row was first created. Used by the email pipeline so
// activity retries and duplicate Gmail pushes are idempotent.
func (s *TransactionWriter) CreateDeduped(
	ctx context.Context,
	txn model.Transaction,
) (*model.Transaction, bool, error) {
	return s.create(ctx, "IMPORT_TRANSACTION", txn, true)
}

// create books txn and its other half in one database transaction and returns
// the saved row. deduped is the pipeline's way in, for CreateDeduped.
func (s *TransactionWriter) create(
	ctx context.Context,
	action string,
	txn model.Transaction,
	deduped bool,
) (saved *model.Transaction, created bool, err error) {
	budgetID := utils.MustBudgetID(ctx)
	txn.BudgetID = budgetID
	if txn.Status == "" {
		txn.Status = model.TransactionStatusManual
	}
	// clear transfer fields in case they are set
	txn.TransferAccountID = nil
	txn.TransferTransactionID = nil

	err = write(ctx, s.tx, action, func(ctx context.Context) error {
		txn := txn
		if err := validateTransactionPayload(txn, budgetID); err != nil {
			return err
		}
		parties, err := s.rules.loadDependencies(ctx, budgetID, txn)
		if err != nil {
			return err
		}
		if !deduped { // the pipeline doesn't split
			if err := s.rules.applySplit(ctx, budgetID, &txn, parties); err != nil {
				return err
			}
		}
		if err := s.rules.checkTransaction(ctx, budgetID, txn, parties); err != nil {
			// The pipeline's category is a guess. One the budget can't take (on a
			// tracking account, from another budget, deleted since) is dropped so the
			// transaction still lands and waits for review, instead of failing the job.
			if !deduped || !errs.HasCode(err, errs.CodeInvalidArgument) {
				return err
			}
			logger.Logger(ctx).Info("dropping a category the budget can't take", "reason", err.Error())
			txn.CategoryID = nil
		}

		if err := s.store.lockTransferAccounts(ctx, budgetID, txn.AccountID, parties.payee.TransferAccountID); err != nil {
			return err
		}
		if err := s.rules.checkOpen(ctx, budgetID, nil, withTransferTo(txn, parties.payee)); err != nil {
			if !deduped || !errors.Is(err, ErrAccountClosed) || txn.DedupeHash == nil {
				return err
			}
			// A retry after the account closed: the payment is already there.
			existing, findErr := s.store.FindByDedupeHash(ctx, budgetID, *txn.DedupeHash)
			if findErr != nil {
				return errs.Wrap(errs.CodeTransactionLookupFailed, "find the message's transaction", findErr)
			}
			if existing == nil {
				return err
			}
			saved, created = existing, false
			return nil
		}
		if deduped {
			if saved, created, err = s.store.CreateDeduped(ctx, txn); err != nil {
				return errs.Wrap(errs.CodeTransactionCreateFailed, "failed to create transaction", err)
			}
			if !created {
				return nil
			}
			txn.ID = saved.ID
		} else {
			rows, err := s.store.Create(ctx, txn)
			if err != nil {
				return errs.Wrap(errs.CodeTransactionCreateFailed, "failed to create transaction", err)
			}
			if len(rows) == 0 {
				return errs.New(errs.CodeTransactionNotCreated, "no transaction was created")
			}
			txn.ID = rows[0].ID
		}

		if parties.payee.TransferAccountID != nil {
			if err := s.transfers.link(ctx, budgetID, txn.ID, &txn, *parties.account, *parties.payee); err != nil {
				return err
			}
			if err := s.store.Update(ctx, budgetID, txn.ID, txn); err != nil {
				return errs.Wrap(errs.CodeTransactionUpdateFailed, "error linking transfer transaction", err)
			}
		}

		// Reload to pick up any mutations from side effects (e.g., transfer linking)
		if saved, err = s.store.GetById(ctx, budgetID, txn.ID); err != nil {
			return errs.Wrap(errs.CodeTransactionLookupFailed, "error reloading created transaction", err)
		}
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return saved, created, nil
}

// withTransferTo is txn as it will be saved with payee: a transfer payee puts
// the other half in its account.
func withTransferTo(txn model.Transaction, payee *model.Payee) model.Transaction {
	txn.TransferAccountID = payee.TransferAccountID
	return txn
}

// Update replaces a transaction and returns its version after the write.
func (s *TransactionWriter) Update(
	ctx context.Context,
	id uuid.UUID,
	txn model.Transaction,
	ifMatch *int64,
) (int64, error) {
	// Create a shorter context for each individual transaction attempt
	txCtx, txCancel := context.WithTimeout(ctx, 30*time.Second)
	defer txCancel()

	budgetId := utils.MustBudgetID(ctx)
	logger.Logger(ctx).Info("updating transaction", "id", id)

	toUpdate := txn

	if err := validateTransactionPayload(toUpdate, budgetId); err != nil {
		return 0, err
	}

	s.locations.enrich(txCtx, &toUpdate)

	var teaches bool
	var version int64
	err := write(txCtx, s.tx, "UPDATE_TRANSACTION", func(txCtx context.Context) (err error) {
		foundTxn, err := s.store.lock(txCtx, budgetId, id, ifMatch)
		if err != nil {
			return err
		}
		// Read the version the write left while the row is still locked, so a
		// later write can't be mistaken for this one.
		defer func() {
			if err == nil {
				version, err = s.store.currentVersion(txCtx, budgetId, id)
			}
		}()

		toUpdate.ID = id
		toUpdate.Status = foundTxn.Status
		if foundTxn.Status == model.TransactionStatusUnapproved {
			toUpdate.Status = model.TransactionStatusApproved
		}
		if err := keepSplit(foundTxn, &toUpdate); err != nil {
			return err
		}
		if foundTxn.Compare(&toUpdate) {
			logger.Logger(txCtx).Info("transaction is the same as the existing transaction, skipping update")
			return nil
		}

		// fetch updated txn account and payee
		parties, err := s.rules.loadDependencies(txCtx, budgetId, toUpdate)
		if err != nil {
			return err
		}
		if err := s.rules.applySplit(txCtx, budgetId, &toUpdate, parties); err != nil {
			return err
		}
		if err := s.rules.checkTransaction(txCtx, budgetId, toUpdate, parties); err != nil {
			return err
		}
		if err := s.store.lockTransferAccounts(txCtx, budgetId, foundTxn.AccountID, foundTxn.TransferAccountID, toUpdate.AccountID, parties.payee.TransferAccountID); err != nil {
			return err
		}
		if err := s.rules.checkOpen(txCtx, budgetId, foundTxn, withTransferTo(toUpdate, parties.payee)); err != nil {
			return err
		}
		if err := s.transfers.reconcile(txCtx, budgetId, *foundTxn, &toUpdate, *parties.account, *parties.payee); err != nil {
			return err
		}
		if err = s.feedback.learnFromEdit(txCtx, budgetId, foundTxn, &toUpdate); err != nil {
			return err
		}
		if err = s.store.Update(txCtx, budgetId, id, toUpdate); err != nil {
			return errs.Wrap(errs.CodeTransactionUpdateFailed, "error updating transaction", err)
		}

		teaches = refiled(foundTxn, &toUpdate)
		return nil
	})
	if err != nil {
		return 0, err
	}
	if teaches {
		s.feedback.rememberPayments(ctx, id)
	}
	s.feedback.receipts.Changed(ctx, id)

	return version, nil
}
