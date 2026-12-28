package service

import (
	"context"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// transferPairs keeps the two halves of a transfer together.
type transferPairs struct {
	store    transactionStore
	accounts repository.AccountRepository
	deletion *TransactionDeletion
}

// create creates the counterpart transaction for a transfer
func (s *transferPairs) create(
	ctx context.Context,
	budgetId uuid.UUID,
	parentId uuid.UUID,
	txn model.Transaction,
	account model.Account,
	payee model.Payee,
) (uuid.UUID, error) {
	// Historical statement imports can point at an entry already recorded
	// independently. Never create another credit/debit or auto-link by amount.
	date := string(txn.Date)
	if ctx.Value(sourceKey{}) == "STATEMENT" || (account.BudgetStartDate != nil && date < *account.BudgetStartDate) {
		from, to := shiftDate(date, -3), shiftDate(date, 3)
		candidates, err := s.store.GetAll(ctx, budgetId, &model.TransactionFilter{AccountIDs: []uuid.UUID{*payee.TransferAccountID}, StartDate: &from, EndDate: &to})
		if err != nil {
			return uuid.Nil, errs.Wrap(errs.CodeTransactionLookupFailed, "checking for an existing transfer", err)
		}
		for _, other := range candidates {
			if other.TransferTransactionID != nil {
				continue // already part of a different transfer
			}
			if other.Status != model.TransactionStatusRejected && other.Amount == -txn.Amount && other.ID != parentId {
				return uuid.Nil, errs.New(errs.CodeInvalidArgument, "Possible existing transfer on %s. Use a regular payee, then review Historical transfers in Settings → Sharing.", other.Date)
			}
		}
	}
	counterpart := model.Transaction{
		BudgetID:              budgetId,
		AccountID:             payee.TransferAccountID,
		PayeeID:               account.TransferPayeeID,
		CategoryID:            nil,
		Amount:                -txn.Amount,
		Date:                  txn.Date,
		Note:                  txn.Note,
		Status:                txn.Status,
		TransferAccountID:     txn.AccountID,
		TransferTransactionID: &parentId,
	}
	if counterpart.Status == "" {
		counterpart.Status = model.TransactionStatusManual
	}
	created, err := s.store.Create(ctx, counterpart)
	if err != nil {
		return uuid.Nil, errs.Wrap(errs.CodeTransferCreateFailed, "error creating transfer transaction", err)
	}
	if len(created) == 0 {
		return uuid.Nil, errs.New(errs.CodeTransferNotCreated, "no transfer transaction was created")
	}
	return created[0].ID, nil
}

// link creates txn's other half and points txn at it; the caller
// saves txn.
func (s *transferPairs) link(
	ctx context.Context,
	budgetId uuid.UUID,
	parentId uuid.UUID,
	txn *model.Transaction,
	account model.Account,
	payee model.Payee,
) error {
	createdId, err := s.create(ctx, budgetId, parentId, *txn, account, payee)
	if err != nil {
		return err
	}
	txn.TransferAccountID = payee.TransferAccountID
	txn.TransferTransactionID = &createdId
	return nil
}

func (s *transferPairs) reconcile(
	ctx context.Context,
	budgetId uuid.UUID,
	foundTxn model.Transaction,
	newTxn *model.Transaction,
	account model.Account,
	payee model.Payee,
) error {
	log := logger.Logger(ctx)
	otherHalf := foundTxn.TransferTransactionID
	isTransfer := payee.TransferAccountID != nil

	if otherHalf == nil || !isTransfer || !equalPtr(foundTxn.PayeeID, newTxn.PayeeID) {
		// Not the transfer it was, if it was one: the old half goes, and a new
		// transfer gets a new one.
		if otherHalf != nil {
			log.Info("no longer the same transfer, deleting counterpart", "transferTxnId", *otherHalf)
			if err := s.deletion.deleteOtherHalf(ctx, budgetId, *otherHalf); err != nil {
				return err
			}
			newTxn.TransferAccountID = nil
			newTxn.TransferTransactionID = nil
		}
		if isTransfer {
			log.Info("now a transfer, creating counterpart")
			return s.link(ctx, budgetId, foundTxn.ID, newTxn, account, payee)
		}
		return nil
	}

	// Same transfer: the other half takes the new amount, date, note and
	// status, and keeps its own category, tags and location. (Rewriting it
	// from scratch dropped the budget side's category when the tracking
	// side was edited.)
	log.Info("updating existing transfer counterpart", "transferTxnId", *otherHalf)
	counterpart, err := s.store.GetById(ctx, budgetId, *otherHalf)
	if err != nil {
		return errs.Wrap(errs.CodeTransactionLookupFailed, "error getting transfer counterpart", err)
	}
	if counterpart.CategoryID != nil && isBudgetAccount(account.Type) {
		// Moved onto a budget account: a transfer between two budget
		// accounts carries no category.
		other, err := s.accounts.GetById(ctx, budgetId, *payee.TransferAccountID)
		if err != nil {
			return errs.Wrap(errs.CodeAccountLookupFailed, "error getting transfer account", err)
		}
		if isBudgetAccount(other.Type) {
			counterpart.CategoryID = nil
		}
	}
	counterpart.AccountID = payee.TransferAccountID
	counterpart.PayeeID = account.TransferPayeeID
	counterpart.Amount = -newTxn.Amount
	counterpart.Date = newTxn.Date
	counterpart.Note = newTxn.Note
	counterpart.Status = newTxn.Status
	counterpart.TransferAccountID = newTxn.AccountID
	counterpart.TransferTransactionID = &foundTxn.ID
	if counterpart.Status == "" {
		counterpart.Status = model.TransactionStatusManual
	}
	if err := s.store.Update(ctx, budgetId, *otherHalf, *counterpart); err != nil {
		return errs.Wrap(errs.CodeTransactionUpdateFailed, "error updating transfer counterpart", err)
	}
	newTxn.TransferAccountID = foundTxn.TransferAccountID
	newTxn.TransferTransactionID = otherHalf
	return nil
}
