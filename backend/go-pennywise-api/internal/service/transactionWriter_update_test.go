package service

import (
	"errors"
	"testing"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestTxnUpdate_WriteFailureRollsBack(t *testing.T) {
	svc, d, f := setupTxn()
	found := f.stored(model.TransactionStatusManual)
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	f.expectDependencies(d)
	d.repo.On("Update", txCtx, f.budgetID, f.txnID, mock.Anything).Return(errors.New("deadlock detected")).Once()

	edited := f.txn()
	edited.Amount = -400
	_, err := svc.Update(f.ctx, f.txnID, edited, nil)

	require.Error(t, err)
	assert.Equal(t, errs.CodeTransactionUpdateFailed, appCode(t, err))
	assert.Equal(t, onceRolledBack, d.dbTxn.counts())
	d.assertExpectations(t)
}

func TestTxnUpdate_UnchangedTransactionCommitsWithoutWrites(t *testing.T) {
	svc, d, f := setupTxn()
	found := f.stored(model.TransactionStatusManual)
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()

	_, err := svc.Update(f.ctx, f.txnID, f.txn(), nil)

	require.NoError(t, err)
	d.repo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	assert.Equal(t, onceCommitted, d.dbTxn.counts())
}

func TestTxnUpdate_ApprovingAnUnapprovedTransaction(t *testing.T) {
	svc, d, f := setupTxn()
	found := f.stored(model.TransactionStatusUnapproved)
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	f.expectDependencies(d)
	// confirmation looks up the prediction; none exists for a manual row
	d.cipher.On("GetByTransactionID", txCtx, f.budgetID, f.txnID).Return(nil, repository.ErrNotFound).Once()
	d.repo.On("Update", txCtx, f.budgetID, f.txnID, mock.MatchedBy(func(t model.Transaction) bool {
		return t.Status == model.TransactionStatusApproved
	})).Return(nil).Once()

	_, err := svc.Update(f.ctx, f.txnID, f.txn(), nil)

	require.NoError(t, err)
	d.assertExpectations(t)
}

func TestTxnUpdate_LookupFailures(t *testing.T) {
	t.Run("missing transaction", func(t *testing.T) {
		svc, d, f := setupTxn()
		d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(nil, repository.ErrNotFound).Once()

		_, err := svc.Update(f.ctx, f.txnID, f.txn(), nil)

		require.ErrorIs(t, err, repository.ErrNotFound)
		assert.Equal(t, errs.CodeTransactionLookupFailed, appCode(t, err))
	})

	t.Run("nil transaction", func(t *testing.T) {
		svc, d, f := setupTxn()
		d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(nil, nil).Once()

		_, err := svc.Update(f.ctx, f.txnID, f.txn(), nil)

		assert.Equal(t, errs.CodeTransactionLookupFailed, appCode(t, err))
	})

	t.Run("id mismatch", func(t *testing.T) {
		svc, d, f := setupTxn()
		d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&model.Transaction{ID: uuid.New()}, nil).Once()

		_, err := svc.Update(f.ctx, f.txnID, f.txn(), nil)

		assert.Equal(t, errs.CodeTransactionLookupFailed, appCode(t, err))
	})
}

func TestTxnVersion_StaleIfMatchWritesNothing(t *testing.T) {
	stale := int64(3)
	writes := map[string]func(svc testTransactions, f txnFixture) error{
		"Update": func(svc testTransactions, f txnFixture) error {
			_, err := svc.Update(f.ctx, f.txnID, f.txn(), &stale)
			return err
		},
		"UpdateStatus": func(svc testTransactions, f txnFixture) error {
			_, err := svc.UpdateStatus(f.ctx, f.txnID, model.TransactionStatusApproved, &stale)
			return err
		},
		"UpdateLocation": func(svc testTransactions, f txnFixture) error {
			_, err := svc.UpdateLocation(f.ctx, f.txnID, model.TransactionLocationReq{}, &stale)
			return err
		},
		"DeleteById": func(svc testTransactions, f txnFixture) error {
			return svc.DeleteById(f.ctx, f.txnID, &stale)
		},
	}
	for name, write := range writes {
		t.Run(name, func(t *testing.T) {
			svc, d, f := setupTxn()
			d.repo.On("LockVersion", txCtx, f.budgetID, f.txnID).Return(int64(4), nil).Once()

			err := write(svc, f)

			assert.Equal(t, errs.CodeTransactionVersionConflict, appCode(t, err))
			for _, method := range []string{"GetById", "Update", "UpdateLocation", "TransitionStatus", "DeleteById"} {
				assert.False(t, d.repo.calledMethod(method), "%s ran after the version check failed", method)
			}
			assert.Equal(t, onceRolledBack, d.dbTxn.counts())
		})
	}
}

func TestTxnVersion_MatchingIfMatchWritesAndReturnsTheNewVersion(t *testing.T) {
	svc, d, f := setupTxn()
	found := f.stored(model.TransactionStatusManual)
	current := int64(4)
	// Checked before the write, read again after it.
	d.repo.On("LockVersion", txCtx, f.budgetID, f.txnID).Return(current, nil).Once()
	d.repo.On("LockVersion", txCtx, f.budgetID, f.txnID).Return(current+1, nil).Once()
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	f.expectDependencies(d)
	d.repo.On("Update", txCtx, f.budgetID, f.txnID, mock.Anything).Return(nil).Once()

	edited := f.txn()
	edited.Amount = -400
	version, err := svc.Update(f.ctx, f.txnID, edited, &current)

	require.NoError(t, err)
	assert.Equal(t, int64(5), version)
	d.assertExpectations(t)
}

func TestTxnVersion_IfMatchOnAMissingTransaction(t *testing.T) {
	svc, d, f := setupTxn()
	d.repo.On("LockVersion", txCtx, f.budgetID, f.txnID).Return(int64(0), repository.ErrNotFound).Once()
	v := int64(1)

	err := svc.DeleteById(f.ctx, f.txnID, &v)

	assert.Equal(t, errs.CodeTransactionLookupFailed, appCode(t, err))
}

func TestTxnUpdate_InvalidPayload(t *testing.T) {
	svc, d, f := setupTxn()
	for _, txn := range []model.Transaction{{}, {BudgetID: uuid.New(), Date: "2025-01-15"}} {
		assert.Error(t, errOf(svc.Update(f.ctx, f.txnID, txn, nil)))
	}
	d.assertExpectations(t)
}

func TestTxnUpdate_RejectedStaysRejected(t *testing.T) {
	svc, d, f := setupTxn()
	found := f.stored(model.TransactionStatusRejected)
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	f.expectDependencies(d)
	d.repo.On("Update", txCtx, f.budgetID, f.txnID, mock.MatchedBy(func(t model.Transaction) bool {
		return t.Status == model.TransactionStatusRejected
	})).Return(nil).Once()

	edited := f.txn()
	edited.Amount = -400
	edited.Status = model.TransactionStatusApproved

	require.NoError(t, errOf(svc.Update(f.ctx, f.txnID, edited, nil)))
	d.assertExpectations(t)
}

func TestTxnUpdate_NewTransferLegFails(t *testing.T) {
	svc, d, f := setupTxn()
	savingsID := uuid.New()
	f.payee.TransferAccountID = &savingsID
	found := f.stored(model.TransactionStatusManual)
	found.CategoryID = nil
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	f.expectDependencies(d)
	d.account.On("GetById", txCtx, f.budgetID, savingsID).Return(&model.Account{Type: "checking"}, nil).Once()
	d.repo.On("Create", txCtx, mock.Anything).Return(nil, assert.AnError).Once()

	edited := f.txn()
	edited.CategoryID = nil
	edited.Amount = -400

	require.Error(t, errOf(svc.Update(f.ctx, f.txnID, edited, nil)))
	assert.Equal(t, onceRolledBack, d.dbTxn.counts())
	d.assertExpectations(t)
}

func TestTxnUpdate_TransferLegFollowsAndKeepsTheStatus(t *testing.T) {
	svc, d, f := setupTxn()
	savingsID, checkingPayeeID, counterpartID := uuid.New(), uuid.New(), uuid.New()
	f.account.TransferPayeeID = &checkingPayeeID
	f.payee.TransferAccountID = &savingsID
	found := f.stored(model.TransactionStatusManual)
	found.CategoryID = nil
	found.TransferTransactionID = &counterpartID
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	d.repo.On("GetById", txCtx, f.budgetID, counterpartID).
		Return(&model.Transaction{ID: counterpartID, BudgetID: f.budgetID}, nil).Once()
	f.expectDependencies(d)
	d.account.On("GetById", txCtx, f.budgetID, savingsID).
		Return(&model.Account{ID: savingsID, Type: "checking"}, nil).Once()
	d.repo.On("Update", txCtx, f.budgetID, counterpartID, mock.MatchedBy(func(t model.Transaction) bool {
		return t.Status == model.TransactionStatusManual && t.Amount == 400 &&
			t.AccountID != nil && *t.AccountID == savingsID &&
			t.PayeeID != nil && *t.PayeeID == checkingPayeeID
	})).Return(nil).Once()
	d.repo.On("Update", txCtx, f.budgetID, f.txnID, mock.MatchedBy(func(t model.Transaction) bool {
		return t.Status == model.TransactionStatusManual &&
			t.TransferTransactionID != nil && *t.TransferTransactionID == counterpartID
	})).Return(nil).Once()

	edited := f.txn()
	edited.CategoryID = nil
	edited.Amount = -400

	require.NoError(t, errOf(svc.Update(f.ctx, f.txnID, edited, nil)))
	d.assertExpectations(t)
}

func TestTxnUpdate_ChangedPayeeIsACorrection(t *testing.T) {
	svc, d, f := setupTxn()
	found := f.pendingTxn()
	found.Status = model.TransactionStatusRejected
	found.PayeeID = new(uuid.New())
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	f.expectDependencies(d)
	d.cipher.On("GetByTransactionID", txCtx, f.budgetID, f.txnID).
		Return(&model.CipherPredictionRecord{TransactionID: f.txnID, Source: model.PredictionSourceRule}, nil).Once()
	d.cipher.On("MarkUserCorrected", txCtx, f.budgetID, f.txnID, &f.payeeID, &f.categoryID).Return(nil).Once()
	d.repo.On("Update", txCtx, f.budgetID, f.txnID, mock.MatchedBy(func(t model.Transaction) bool {
		return t.ID == f.txnID && t.PayeeID != nil && *t.PayeeID == f.payeeID &&
			t.Status == model.TransactionStatusRejected
	})).Return(nil).Once()

	require.NoError(t, errOf(svc.Update(f.ctx, f.txnID, f.txn(), nil)))
	d.assertExpectations(t) // the cipher client has no expectations: embedding here would panic
}

// Approving a prediction that was already right is a confirmation, not a
// correction: it must still teach the pipeline (payee rule + embedding) but
// must not mark the prediction user-corrected.
func TestTxnUpdate_ApprovingAnUnchangedPredictionIsNotACorrection(t *testing.T) {
	svc, d, f := setupTxn()
	found := f.pendingTxn()
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	f.expectDependencies(d)
	d.cipher.On("GetByTransactionID", txCtx, f.budgetID, f.txnID).
		Return(&model.CipherPredictionRecord{TransactionID: f.txnID, Source: model.PredictionSourceLLM}, nil).Once()
	d.repo.On("Update", txCtx, f.budgetID, f.txnID, mock.MatchedBy(func(t model.Transaction) bool {
		return t.ID == f.txnID && t.Status == model.TransactionStatusApproved
	})).Return(nil).Once()

	// Same payee and category. The note keeps the update from being a no-op.
	edited := f.txn()
	edited.Note = "dinner"

	require.NoError(t, errOf(svc.Update(f.ctx, f.txnID, edited, nil)))
	assert.Equal(t, []uuid.UUID{f.txnID}, d.cipher.reviewed, "approving is a review")
	d.assertExpectations(t) // MarkUserCorrected or an embedding would panic
}
