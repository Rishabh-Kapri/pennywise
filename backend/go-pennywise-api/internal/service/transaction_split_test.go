package service

import (
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestTxnUpdate_Split(t *testing.T) {
	other := uuid.New()
	parts := func(f txnFixture) model.CategoryParts {
		return model.CategoryParts{{CategoryID: f.categoryID, Amount: -100}, {CategoryID: other, Amount: -150}}
	}
	run := func(t *testing.T, found, edited model.Transaction, f txnFixture) (*model.Transaction, error) {
		t.Helper()
		svc, d := newTxnSvc()
		found.ID, found.Status = f.txnID, model.TransactionStatusManual
		d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil)
		d.budget.On("GetById", txCtx, f.budgetID).Return(f.budget, nil).Maybe()
		d.account.On("GetById", txCtx, f.budgetID, mock.Anything).Return(f.account, nil).Maybe()
		d.payee.On("GetById", txCtx, f.budgetID, f.payeeID).Return(f.payee, nil).Maybe()
		d.cipher.On("GetByTransactionID", mock.Anything, mock.Anything, mock.Anything).Return(nil, nil).Maybe()
		var saved *model.Transaction
		d.repo.On("Update", txCtx, f.budgetID, f.txnID, mock.Anything).Run(func(args mock.Arguments) {
			txn := args.Get(3).(model.Transaction)
			saved = &txn
		}).Return(nil).Maybe()
		_, err := svc.Update(f.ctx, f.txnID, edited, nil)
		return saved, err
	}
	splitTxn := func(f txnFixture) model.Transaction {
		txn := f.txn()
		txn.CategoryID, txn.CategoryParts = &other, parts(f)
		return txn
	}

	t.Run("the largest part becomes the category", func(t *testing.T) {
		f := newTxnFixture()
		edited := f.txn()
		edited.CategoryParts = parts(f)
		saved, err := run(t, f.txn(), edited, f)
		require.NoError(t, err)
		require.Equal(t, other, *saved.CategoryID)
		require.Equal(t, parts(f), saved.CategoryParts)
	})
	t.Run("an app that doesn't know about splits keeps them", func(t *testing.T) {
		f := newTxnFixture()
		edited := splitTxn(f)
		edited.CategoryParts, edited.Note = nil, "from an old app"
		saved, err := run(t, splitTxn(f), edited, f)
		require.NoError(t, err)
		require.Equal(t, parts(f), saved.CategoryParts)
	})
	t.Run("but can't change what they add up to", func(t *testing.T) {
		f := newTxnFixture()
		amount, category := splitTxn(f), splitTxn(f)
		amount.CategoryParts, amount.Amount = nil, -300
		category.CategoryParts, category.CategoryID = nil, &f.categoryID
		for _, edited := range []model.Transaction{amount, category} {
			saved, err := run(t, splitTxn(f), edited, f)
			require.ErrorContains(t, err, "split over several categories")
			require.Nil(t, saved)
		}
	})
	t.Run("an empty list removes the split", func(t *testing.T) {
		f := newTxnFixture()
		edited := splitTxn(f)
		edited.CategoryParts = model.CategoryParts{}
		saved, err := run(t, splitTxn(f), edited, f)
		require.NoError(t, err)
		require.Nil(t, saved.CategoryParts)
	})
	t.Run("a transfer or tracking account can't be split", func(t *testing.T) {
		f := newTxnFixture()
		loan := uuid.New()
		f.payee.TransferAccountID = &loan
		_, err := run(t, f.txn(), splitTxn(f), f)
		require.ErrorContains(t, err, "transfer")
		f = newTxnFixture()
		f.account.Type = "asset"
		_, err = run(t, f.txn(), splitTxn(f), f)
		require.ErrorContains(t, err, "tracking")
	})
	t.Run("splitting isn't a correction of the category", func(t *testing.T) {
		f := newTxnFixture()
		before, after := f.txn(), splitTxn(f)
		require.False(t, transactionMappingChanged(&before, &after))
	})
}
