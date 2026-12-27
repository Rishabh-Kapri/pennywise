package service

import (
	"errors"
	"testing"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestTxnDelete_TransferRemovesBothLegs(t *testing.T) {
	svc, d, f := setupTxn()
	counterpartID := uuid.New()
	found := f.stored("")
	found.TransferTransactionID = &counterpartID
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	d.repo.On("DeleteById", txCtx, f.budgetID, counterpartID).Return(nil).Once()
	d.repo.On("DeleteById", txCtx, f.budgetID, f.txnID).Return(nil).Once()

	err := svc.DeleteById(f.ctx, f.txnID, nil)

	require.NoError(t, err)
	assert.Equal(t, onceCommitted, d.dbTxn.counts())
	d.assertExpectations(t)
}

// C9: selecting both halves of a transfer deletes the pair once; the second
// half, already gone, is skipped instead of failing the batch.
func TestTxnBulkDelete_BothHalvesOfATransfer(t *testing.T) {
	svc, d, f := setupTxn()
	otherID := uuid.New()
	found := f.stored("")
	found.TransferTransactionID = &otherID
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	d.repo.On("DeleteById", txCtx, f.budgetID, otherID).Return(nil).Once()
	d.repo.On("DeleteById", txCtx, f.budgetID, f.txnID).Return(nil).Once()
	d.repo.On("LockVersion", txCtx, f.budgetID, f.txnID).Return(int64(1), nil).Once()
	d.repo.On("LockVersion", txCtx, f.budgetID, otherID).Return(int64(0), repository.ErrNotFound).Once()

	deleted, err := svc.BulkDelete(f.ctx, []uuid.UUID{f.txnID, otherID})

	require.NoError(t, err)
	assert.Equal(t, 1, deleted)
	assert.ElementsMatch(t, []uuid.UUID{otherID, f.txnID}, d.cipher.deletedFor)
	d.assertExpectations(t)
}

func TestTxnDelete_FailureRollsBack(t *testing.T) {
	svc, d, f := setupTxn()
	found := f.stored("")
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	d.repo.On("DeleteById", txCtx, f.budgetID, f.txnID).Return(errors.New("fk violation")).Once()

	err := svc.DeleteById(f.ctx, f.txnID, nil)

	require.Error(t, err)
	assert.Equal(t, errs.CodeTransactionDeleteFailed, appCode(t, err))
	assert.Equal(t, onceRolledBack, d.dbTxn.counts())
}

func TestTxnDelete_MissingTransaction(t *testing.T) {
	svc, d, f := setupTxn()
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(nil, nil).Once()

	err := svc.DeleteById(f.ctx, f.txnID, nil)

	assert.Equal(t, errs.CodeTransactionLookupFailed, appCode(t, err))
	d.repo.AssertNotCalled(t, "DeleteById", mock.Anything, mock.Anything, mock.Anything)
}

func TestTxnDelete_LookupAndCounterpartFailures(t *testing.T) {
	svc, d, f := setupTxn()
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(nil, assert.AnError).Once()
	require.Error(t, svc.DeleteById(f.ctx, f.txnID, nil))

	counterpartID := uuid.New()
	found := f.stored("")
	found.TransferTransactionID = &counterpartID
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	d.repo.On("DeleteById", txCtx, f.budgetID, counterpartID).Return(assert.AnError).Once()
	require.Error(t, svc.DeleteById(f.ctx, f.txnID, nil))
	d.assertExpectations(t)
}

func TestTxnDelete_RemovesItsPrediction(t *testing.T) {
	svc, d, f := setupTxn()
	found := f.stored("")
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	d.repo.On("DeleteById", txCtx, f.budgetID, f.txnID).Return(nil).Once()

	require.NoError(t, svc.DeleteById(f.ctx, f.txnID, nil))
	assert.Equal(t, []uuid.UUID{f.txnID}, d.cipher.deletedFor)
	d.assertExpectations(t)
}

// Here the second half's version lock still succeeds and only its read finds nothing.
func TestTxnBulkDelete_OtherHalfAlreadyGone(t *testing.T) {
	svc, d, f := setupTxn()
	otherID := uuid.New()
	found := f.stored("")
	found.TransferTransactionID = &otherID
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	d.repo.On("DeleteById", txCtx, f.budgetID, otherID).Return(nil).Once()
	d.repo.On("DeleteById", txCtx, f.budgetID, f.txnID).Return(nil).Once()
	d.repo.On("GetById", txCtx, f.budgetID, otherID).Return(nil, nil).Once()

	deleted, err := svc.BulkDelete(f.ctx, []uuid.UUID{f.txnID, otherID})

	require.NoError(t, err)
	assert.Equal(t, 1, deleted)
	d.assertExpectations(t)
}

func TestTxnBulkDelete_AFailureFailsTheBatch(t *testing.T) {
	svc, d, f := setupTxn()
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(nil, assert.AnError).Once()

	deleted, err := svc.BulkDelete(f.ctx, []uuid.UUID{f.txnID, uuid.New()})

	require.Error(t, err)
	assert.Zero(t, deleted)
}
