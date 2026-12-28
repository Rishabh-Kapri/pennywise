package service

import (
	"context"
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

func TestTxnCreate_RunsEveryWriteInOneCommittedTransaction(t *testing.T) {
	svc, d, f := setupTxn()
	f.expectDependencies(d)

	created := f.stored("")
	d.repo.On("Create", txCtx, mock.MatchedBy(func(txn model.Transaction) bool {
		return txn.Status == model.TransactionStatusManual && txn.TransferAccountID == nil
	})).Return([]model.Transaction{created}, nil).Once()
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&created, nil).Once()

	res, err := svc.Create(f.ctx, f.txn())

	require.NoError(t, err)
	require.Len(t, res, 1)
	assert.Equal(t, f.txnID, res[0].ID)
	assert.Equal(t, onceCommitted, d.dbTxn.counts())
	d.assertExpectations(t)
}

func TestTxnCreate_RepoFailureRollsBackAndSkipsSideEffects(t *testing.T) {
	svc, d, f := setupTxn()
	f.expectDependencies(d)
	d.repo.On("Create", txCtx, mock.Anything).Return(nil, errors.New("unique violation")).Once()

	_, err := svc.Create(f.ctx, f.txn())

	require.Error(t, err)
	assert.Equal(t, errs.CodeTransactionCreateFailed, appCode(t, err))
	assert.Equal(t, onceRolledBack, d.dbTxn.counts())
	d.assertExpectations(t)
}

func TestTxnCreate_BeginFailureTouchesNoRepository(t *testing.T) {
	svc, d, f := setupTxn()
	d.dbTxn.beginErr = errors.New("connection refused")

	_, err := svc.Create(f.ctx, f.txn())

	require.ErrorIs(t, err, d.dbTxn.beginErr)
	d.assertExpectations(t) // no expectations set: any repository call would panic
}

func TestTxnCreate_InvalidPayloadNeverOpensATransaction(t *testing.T) {
	tests := map[string]func(*model.Transaction){
		"missing account": func(txn *model.Transaction) { txn.AccountID = nil },
		"missing payee":   func(txn *model.Transaction) { txn.PayeeID = nil },
		"bad date":        func(txn *model.Transaction) { txn.Date = "12/10/2026" },
		"empty date":      func(txn *model.Transaction) { txn.Date = "" },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			svc, d, f := setupTxn()
			txn := f.txn()
			mutate(&txn)

			_, err := svc.Create(f.ctx, txn)

			require.Error(t, err)
			assert.Zero(t, d.dbTxn.counts(), "no transaction was opened")
		})
	}
}

// The budget always comes from the request context: a payload naming another
// budget is written to the caller's budget, never to the one it names.
func TestTxnCreate_StampsTheContextBudget(t *testing.T) {
	svc, d, f := setupTxn()
	f.expectDependencies(d)
	txn := f.txn()
	txn.BudgetID = uuid.New()
	created := f.stored("")
	d.repo.On("Create", txCtx, mock.MatchedBy(func(t model.Transaction) bool { return t.BudgetID == f.budgetID })).
		Return([]model.Transaction{created}, nil).Once()
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&created, nil).Once()

	_, err := svc.Create(f.ctx, txn)

	require.NoError(t, err)
	d.assertExpectations(t)
}

func TestTxnCreate_InflowCategory(t *testing.T) {
	svc, d, f := setupTxn()
	f.expectDependencies(d)
	txn := f.txn()
	txn.CategoryID = &f.inflowID
	txn.Amount = 5000
	created := txn
	created.ID = f.txnID
	d.repo.On("Create", txCtx, mock.Anything).Return([]model.Transaction{created}, nil).Once()
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&created, nil).Once()

	_, err := svc.Create(f.ctx, txn)

	require.NoError(t, err)
	d.assertExpectations(t)
}

func TestTxnCreate_TransferCreatesAndLinksCounterpartInTheSameTransaction(t *testing.T) {
	svc, d, f := setupTxn()
	savingsID, savingsPayeeID, checkingPayeeID := uuid.New(), uuid.New(), uuid.New()
	f.account.TransferPayeeID = &checkingPayeeID
	f.payee.TransferAccountID = &savingsID
	d.budget.On("GetById", txCtx, f.budgetID).Return(f.budget, nil).Once()
	d.account.On("GetById", txCtx, f.budgetID, f.accountID).Return(f.account, nil).Once()
	d.payee.On("GetById", txCtx, f.budgetID, f.payeeID).Return(f.payee, nil).Once()
	d.account.On("GetById", txCtx, f.budgetID, savingsID).
		Return(&model.Account{ID: savingsID, Type: "savings", TransferPayeeID: &savingsPayeeID}, nil).Once()

	txn := f.txn()
	txn.CategoryID = nil // budget → budget transfers carry no category
	main := txn
	main.ID = f.txnID
	counterpartID := uuid.New()

	d.repo.On("Create", txCtx, mock.MatchedBy(func(t model.Transaction) bool { return *t.AccountID == f.accountID })).
		Return([]model.Transaction{main}, nil).Once()
	d.repo.On("Create", txCtx, mock.MatchedBy(func(t model.Transaction) bool {
		return *t.AccountID == savingsID && t.Amount == 250 && *t.PayeeID == checkingPayeeID &&
			*t.TransferTransactionID == f.txnID && t.CategoryID == nil
	})).Return([]model.Transaction{{ID: counterpartID}}, nil).Once()
	d.repo.On("Update", txCtx, f.budgetID, f.txnID, mock.MatchedBy(func(t model.Transaction) bool {
		return t.TransferTransactionID != nil && *t.TransferTransactionID == counterpartID &&
			*t.TransferAccountID == savingsID
	})).Return(nil).Once()
	linked := main
	linked.TransferTransactionID = &counterpartID
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&linked, nil).Once()

	res, err := svc.Create(f.ctx, txn)

	require.NoError(t, err)
	assert.Equal(t, counterpartID, *res[0].TransferTransactionID)
	assert.Equal(t, onceCommitted, d.dbTxn.counts(), "both legs of a transfer must commit together")
	d.assertExpectations(t)
}

func TestTxnCreate_BudgetTransferWithCategoryIsRejected(t *testing.T) {
	svc, d, f := setupTxn()
	savingsID := uuid.New()
	f.payee.TransferAccountID = &savingsID
	d.budget.On("GetById", txCtx, f.budgetID).Return(f.budget, nil).Once()
	d.account.On("GetById", txCtx, f.budgetID, f.accountID).Return(f.account, nil).Once()
	d.payee.On("GetById", txCtx, f.budgetID, f.payeeID).Return(f.payee, nil).Once()
	d.account.On("GetById", txCtx, f.budgetID, savingsID).Return(&model.Account{ID: savingsID, Type: "savings"}, nil).Once()

	_, err := svc.Create(f.ctx, f.txn())

	require.Error(t, err)
	assert.Equal(t, errs.CodeInvalidArgument, appCode(t, err))
	assert.Equal(t, onceRolledBack, d.dbTxn.counts())
	d.assertExpectations(t)
}

func TestTxnCreateInTx_JoinsTheCallersTransaction(t *testing.T) {
	svc, d, f := setupTxn()
	f.expectDependencies(d)
	created := f.stored("")
	d.repo.On("Create", txCtx, mock.Anything).Return([]model.Transaction{created}, nil).Once()
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&created, nil).Once()

	err := d.dbTxn.Do(f.ctx, func(ctx context.Context) error {
		_, err := svc.CreateInTx(ctx, f.txn())
		return err
	})

	require.NoError(t, err)
	assert.Equal(t, onceCommitted, d.dbTxn.counts(), "CreateInTx inside an open transaction must not begin another")
	d.assertExpectations(t)
}

func TestTxnCreateInTx_FailureRollsBackTheCallersWork(t *testing.T) {
	svc, d, f := setupTxn()
	f.expectDependencies(d)
	d.repo.On("Create", txCtx, mock.Anything).Return(nil, errors.New("boom")).Once()
	callerWrote := false

	err := d.dbTxn.Do(f.ctx, func(ctx context.Context) error {
		callerWrote = true // stands in for the caller's own writes earlier in the unit
		_, err := svc.CreateInTx(ctx, f.txn())
		return err
	})

	require.Error(t, err)
	assert.True(t, callerWrote)
	assert.Equal(t, onceRolledBack, d.dbTxn.counts())
}

func TestTxnCreateDeduped_NewRowAppliesSideEffectsAndReloads(t *testing.T) {
	svc, d, f := setupTxn()
	f.expectDependencies(d)
	stored := f.stored(model.TransactionStatusManual)
	d.repo.On("CreateDeduped", txCtx, mock.MatchedBy(func(t model.Transaction) bool {
		return t.Status == model.TransactionStatusManual
	})).Return(&stored, true, nil).Once()
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&stored, nil).Once()

	got, created, err := svc.CreateDeduped(f.ctx, f.txn())

	require.NoError(t, err)
	assert.True(t, created)
	assert.Equal(t, f.txnID, got.ID)
	assert.Equal(t, onceCommitted, d.dbTxn.counts())
	d.assertExpectations(t)
}

func TestTxnCreateDeduped_DuplicateReturnsExistingWithoutSideEffects(t *testing.T) {
	svc, d, f := setupTxn()
	f.expectDependencies(d)
	existing := f.stored("")
	d.repo.On("CreateDeduped", txCtx, mock.Anything).Return(&existing, false, nil).Once()

	got, created, err := svc.CreateDeduped(f.ctx, f.txn())

	require.NoError(t, err)
	assert.False(t, created)
	assert.Equal(t, f.txnID, got.ID)
	d.repo.AssertNotCalled(t, "GetById", mock.Anything, mock.Anything, mock.Anything)
	d.assertExpectations(t)
}

func TestTxnCreateDeduped_KeepsAnExplicitStatus(t *testing.T) {
	svc, d, f := setupTxn()
	f.expectDependencies(d)
	txn := f.txn()
	txn.Status = model.TransactionStatusUnapproved
	d.repo.On("CreateDeduped", txCtx, mock.MatchedBy(func(t model.Transaction) bool {
		return t.Status == model.TransactionStatusUnapproved
	})).Return(&model.Transaction{ID: f.txnID}, false, nil).Once()

	_, _, err := svc.CreateDeduped(f.ctx, txn)

	require.NoError(t, err)
	d.assertExpectations(t)
}

func TestTxnCreateDeduped_Failures(t *testing.T) {
	t.Run("repository error rolls back", func(t *testing.T) {
		svc, d, f := setupTxn()
		f.expectDependencies(d)
		d.repo.On("CreateDeduped", txCtx, mock.Anything).Return(nil, false, errors.New("boom")).Once()

		_, created, err := svc.CreateDeduped(f.ctx, f.txn())

		require.Error(t, err)
		assert.False(t, created)
		assert.Equal(t, errs.CodeTransactionCreateFailed, appCode(t, err))
		assert.Equal(t, onceRolledBack, d.dbTxn.counts())
	})

	t.Run("invalid payload", func(t *testing.T) {
		svc, d, f := setupTxn()
		txn := f.txn()
		txn.AccountID = nil

		_, _, err := svc.CreateDeduped(f.ctx, txn)

		require.Error(t, err)
		assert.Equal(t, errs.CodeInvalidArgument, appCode(t, err))
		d.assertExpectations(t)
	})

	t.Run("dependency lookup fails", func(t *testing.T) {
		svc, d, f := setupTxn()
		d.budget.On("GetById", txCtx, f.budgetID).Return(nil, repository.ErrNotFound).Once()

		_, _, err := svc.CreateDeduped(f.ctx, f.txn())

		require.Error(t, err)
		assert.Equal(t, errs.CodeBudgetLookupFailed, appCode(t, err))
		assert.ErrorIs(t, err, repository.ErrNotFound)
	})

	t.Run("reload fails after insert", func(t *testing.T) {
		svc, d, f := setupTxn()
		f.expectDependencies(d)
		d.repo.On("CreateDeduped", txCtx, mock.Anything).Return(&model.Transaction{ID: f.txnID}, true, nil).Once()
		d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(nil, errors.New("lost connection")).Once()

		_, _, err := svc.CreateDeduped(f.ctx, f.txn())

		require.Error(t, err)
		assert.Equal(t, errs.CodeTransactionLookupFailed, appCode(t, err))
		assert.Equal(t, onceRolledBack, d.dbTxn.counts())
	})
}

// The pipeline's category is a guess: one the budget can't take is dropped
// so the message still lands for review.
func TestTxnCreateDeduped_DropsACategoryOnATrackingAccount(t *testing.T) {
	svc, d, f := setupTxn()
	f.account.Type = "loan"
	f.expectDependencies(d)
	stored := f.stored("")
	d.repo.On("CreateDeduped", txCtx, mock.MatchedBy(func(t model.Transaction) bool {
		return t.CategoryID == nil
	})).Return(&stored, true, nil).Once()
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&stored, nil).Once()

	_, created, err := svc.CreateDeduped(f.ctx, f.txn())

	require.NoError(t, err)
	assert.True(t, created)
	d.assertExpectations(t)
}

func TestTxnCreate_RefusesACategoryOfAnotherBudget(t *testing.T) {
	svc, d, f := setupTxn()
	f.expectDependencies(d)
	d.category.ExpectedCalls = nil
	d.category.On("GetByIdSimplified", txCtx, f.budgetID, f.categoryID).Return(nil, repository.ErrNotFound).Once()

	_, err := svc.Create(f.ctx, f.txn())

	require.Error(t, err)
	assert.Equal(t, errs.CodeInvalidArgument, appCode(t, err))
	d.repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

func TestTxnCreate_BudgetLookupFails(t *testing.T) {
	svc, d, f := setupTxn()
	d.budget.On("GetById", txCtx, f.budgetID).Return(nil, assert.AnError).Once()

	_, err := svc.Create(f.ctx, f.txn())

	assert.Equal(t, errs.CodeBudgetLookupFailed, appCode(t, err))
	d.assertExpectations(t)
}

func TestTxnCreate_NoRowIsAnError(t *testing.T) {
	svc, d, f := setupTxn()
	f.expectDependencies(d)
	d.repo.On("Create", txCtx, mock.Anything).Return([]model.Transaction{}, nil).Once()

	_, err := svc.Create(f.ctx, f.txn())

	assert.Equal(t, errs.CodeTransactionNotCreated, appCode(t, err))
	d.assertExpectations(t)
}
