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

	deleted, err := svc.BulkDelete(f.ctx, []uuid.UUID{f.txnID, otherID}, nil)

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

	deleted, err := svc.BulkDelete(f.ctx, []uuid.UUID{f.txnID, otherID}, nil)

	require.NoError(t, err)
	assert.Equal(t, 1, deleted)
	d.assertExpectations(t)
}

func TestTxnBulkDelete_AFailureFailsTheBatch(t *testing.T) {
	svc, d, f := setupTxn()
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(nil, assert.AnError).Once()

	deleted, err := svc.BulkDelete(f.ctx, []uuid.UUID{f.txnID, uuid.New()}, nil)

	require.Error(t, err)
	assert.Zero(t, deleted)
}

// Every version is checked before the first delete, whatever order the ids come in.
func TestTxnBulkDelete_StaleSelectionRollsBackWholeBatch(t *testing.T) {
	staleID := uuid.New()
	for _, staleFirst := range []bool{true, false} {
		svc, d, f := setupTxn()
		d.repo.On("LockVersion", txCtx, f.budgetID, f.txnID).Return(int64(1), nil).Maybe()
		d.repo.On("LockVersion", txCtx, f.budgetID, staleID).Return(int64(2), nil).Once()
		ids := []uuid.UUID{f.txnID, staleID}
		if staleFirst {
			ids = []uuid.UUID{staleID, f.txnID}
		}

		deleted, err := svc.BulkDelete(f.ctx, ids, map[uuid.UUID]int64{f.txnID: 1, staleID: 1})

		assert.Equal(t, errs.CodeTransactionVersionConflict, appCode(t, err))
		assert.Zero(t, deleted)
		assert.Equal(t, onceRolledBack, d.dbTxn.counts())
		d.repo.AssertNotCalled(t, "DeleteById", mock.Anything, mock.Anything, mock.Anything)
	}
}

// Deleting one leg bumps the other's version, which mustn't read as a conflict.
func TestTxnBulkDelete_BothCurrentLegsWithVersions(t *testing.T) {
	svc, d, f := setupTxn()
	otherID := uuid.New()
	found := f.stored("")
	found.TransferTransactionID = &otherID
	d.repo.On("LockVersion", txCtx, f.budgetID, f.txnID).Return(int64(4), nil).Twice()
	d.repo.On("LockVersion", txCtx, f.budgetID, otherID).Return(int64(7), nil).Once()
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	d.repo.On("DeleteById", txCtx, f.budgetID, otherID).Return(nil).Once()
	d.repo.On("DeleteById", txCtx, f.budgetID, f.txnID).Return(nil).Once()
	d.repo.On("LockVersion", txCtx, f.budgetID, otherID).Return(int64(0), repository.ErrNotFound).Once()

	deleted, err := svc.BulkDelete(f.ctx, []uuid.UUID{f.txnID, otherID}, map[uuid.UUID]int64{f.txnID: 4, otherID: 7})

	require.NoError(t, err)
	assert.Equal(t, 1, deleted)
	d.assertExpectations(t)
}

// A row someone else already deleted is what the caller wanted, not a conflict.
func TestTxnBulkDelete_SkipsAVersionedRowAlreadyGone(t *testing.T) {
	svc, d, f := setupTxn()
	d.repo.On("LockVersion", txCtx, f.budgetID, f.txnID).Return(int64(0), repository.ErrNotFound).Twice()

	deleted, err := svc.BulkDelete(f.ctx, []uuid.UUID{f.txnID}, map[uuid.UUID]int64{f.txnID: 1})

	require.NoError(t, err)
	assert.Zero(t, deleted)
	d.assertExpectations(t)
}
