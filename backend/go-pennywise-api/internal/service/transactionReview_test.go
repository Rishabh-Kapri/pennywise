package service

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

func TestTxnUpdateStatus_RejectMovesInsideATransaction(t *testing.T) {
	svc, d, f := setupTxn()
	found := f.pendingTxn()
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	d.repo.On("TransitionStatus", txCtx, f.budgetID, f.txnID,
		model.TransactionStatusUnapproved, model.TransactionStatusRejected).Return(true, nil).Once()

	require.NoError(t, errOf(svc.UpdateStatus(f.ctx, f.txnID, model.TransactionStatusRejected, nil)))

	assert.Equal(t, onceCommitted, d.dbTxn.counts())
	d.assertExpectations(t)
}

func TestTxnUpdateStatus_ApprovalWithoutPredictionDoesNotLearn(t *testing.T) {
	svc, d, f := setupTxn()
	broker := &countingBroker{}
	svc.Feedback.broker = broker
	found := f.pendingTxn()
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	d.cipher.On("GetByTransactionID", txCtx, f.budgetID, f.txnID).Return(nil, repository.ErrNotFound).Once()
	d.repo.On("TransitionStatus", txCtx, f.budgetID, f.txnID,
		model.TransactionStatusUnapproved, model.TransactionStatusApproved).Return(true, nil).Once()

	require.NoError(t, errOf(svc.UpdateStatus(f.ctx, f.txnID, model.TransactionStatusApproved, nil)))
	assert.Equal(t, 0, broker.queued)
	d.assertExpectations(t)
}

func TestTxnUpdateStatus_ApprovingAPredictionLearnsOnce(t *testing.T) {
	svc, d, f := setupTxn()
	broker := &countingBroker{}
	svc.Feedback.broker = broker
	pending := f.pendingTxn()
	approved := pending
	approved.Status = model.TransactionStatusApproved
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&pending, nil).Once()
	d.cipher.On("GetByTransactionID", txCtx, f.budgetID, f.txnID).
		Return(&model.CipherPredictionRecord{TransactionID: f.txnID}, nil).Once()
	d.repo.On("TransitionStatus", txCtx, f.budgetID, f.txnID,
		model.TransactionStatusUnapproved, model.TransactionStatusApproved).Return(true, nil).Once()

	require.NoError(t, errOf(svc.UpdateStatus(f.ctx, f.txnID, model.TransactionStatusApproved, nil)))
	assert.Equal(t, 1, broker.queued)

	// Approving again finds it approved: no write, no second round of learning.
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&approved, nil).Once()
	require.NoError(t, errOf(svc.UpdateStatus(f.ctx, f.txnID, model.TransactionStatusApproved, nil)))
	assert.Equal(t, 1, broker.queued)
	d.repo.AssertNumberOfCalls(t, "TransitionStatus", 1)
	d.assertExpectations(t)
}

func TestTxnUpdateStatus_RefusesMovesOutsideTheTable(t *testing.T) {
	tests := []struct {
		from, to model.TransactionStatus
	}{
		{model.TransactionStatusManual, model.TransactionStatusUnapproved},
		{model.TransactionStatusManual, model.TransactionStatusApproved},
		{model.TransactionStatusApproved, model.TransactionStatusUnapproved},
		{model.TransactionStatusApproved, model.TransactionStatusRejected},
		{model.TransactionStatusRejected, model.TransactionStatusApproved},
		{model.TransactionStatusUnapproved, model.TransactionStatusManual},
	}
	for _, tt := range tests {
		t.Run(string(tt.from)+"->"+string(tt.to), func(t *testing.T) {
			svc, d, f := setupTxn()
			found := f.pendingTxn()
			found.Status = tt.from
			d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()

			_, err := svc.UpdateStatus(f.ctx, f.txnID, tt.to, nil)

			assert.Equal(t, errs.CodeTransactionInvalidStatus, appCode(t, err))
			d.repo.AssertNotCalled(t, "TransitionStatus",
				mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			assert.Equal(t, onceRolledBack, d.dbTxn.counts())
		})
	}
}

func TestTxnUpdateStatus_UndoRejection(t *testing.T) {
	svc, d, f := setupTxn()
	found := f.pendingTxn()
	found.Status = model.TransactionStatusRejected
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	d.repo.On("TransitionStatus", txCtx, f.budgetID, f.txnID,
		model.TransactionStatusRejected, model.TransactionStatusUnapproved).Return(true, nil).Once()

	require.NoError(t, errOf(svc.UpdateStatus(f.ctx, f.txnID, model.TransactionStatusUnapproved, nil)))
	d.assertExpectations(t)
}

func TestTxnUpdateStatus_UnknownStatusIsInvalid(t *testing.T) {
	svc, d, f := setupTxn()

	_, err := svc.UpdateStatus(f.ctx, f.txnID, model.TransactionStatus("MAYBE"), nil)

	assert.Equal(t, errs.CodeInvalidArgument, appCode(t, err))
	d.repo.AssertNotCalled(t, "GetById", mock.Anything, mock.Anything, mock.Anything)
}

func TestTxnUpdateStatus_MissingTransaction(t *testing.T) {
	svc, d, f := setupTxn()
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(nil, repository.ErrNotFound).Once()

	_, err := svc.UpdateStatus(f.ctx, f.txnID, model.TransactionStatusRejected, nil)

	assert.Equal(t, errs.CodeTransactionLookupFailed, appCode(t, err))
}

func TestTxnUpdateStatus_TransferMovesBothHalves(t *testing.T) {
	svc, d, f := setupTxn()
	counterpartID := uuid.New()
	found := f.pendingTxn()
	found.TransferTransactionID = &counterpartID
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	d.repo.On("TransitionStatus", txCtx, f.budgetID, f.txnID,
		model.TransactionStatusUnapproved, model.TransactionStatusRejected).Return(true, nil).Once()
	d.repo.On("TransitionStatus", txCtx, f.budgetID, counterpartID,
		model.TransactionStatusUnapproved, model.TransactionStatusRejected).Return(true, nil).Once()

	require.NoError(t, errOf(svc.UpdateStatus(f.ctx, f.txnID, model.TransactionStatusRejected, nil)))
	d.assertExpectations(t)
}

func TestTxnUpdateStatus_AStatusThatMovedMeanwhileConflicts(t *testing.T) {
	svc, d, f := setupTxn()
	found := f.pendingTxn()
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	d.cipher.On("GetByTransactionID", txCtx, f.budgetID, f.txnID).Return(nil, repository.ErrNotFound).Once()
	d.repo.On("TransitionStatus", txCtx, f.budgetID, f.txnID,
		model.TransactionStatusUnapproved, model.TransactionStatusApproved).Return(false, nil).Once()

	_, err := svc.UpdateStatus(f.ctx, f.txnID, model.TransactionStatusApproved, nil)

	assert.Equal(t, errs.CodeTransactionInvalidStatus, appCode(t, err))
}

func TestTxnUpdateStatus_WriteFailureIsWrapped(t *testing.T) {
	svc, d, f := setupTxn()
	found := f.pendingTxn()
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	d.cipher.On("GetByTransactionID", txCtx, f.budgetID, f.txnID).
		Return(&model.CipherPredictionRecord{TransactionID: f.txnID}, nil).Once()
	d.repo.On("TransitionStatus", txCtx, f.budgetID, f.txnID,
		model.TransactionStatusUnapproved, model.TransactionStatusApproved).Return(false, errors.New("boom")).Once()

	_, err := svc.UpdateStatus(f.ctx, f.txnID, model.TransactionStatusApproved, nil)

	assert.Equal(t, errs.CodeTransactionUpdateFailed, appCode(t, err))
	d.client.AssertNotCalled(t, "GenerateTransactionEmbedding", mock.Anything, mock.Anything)
}

func TestTxnUpdateStatus_TransferRejectsPartialTransition(t *testing.T) {
	svc, d, f := setupTxn()
	counterpartID := uuid.New()
	found := f.pendingTxn()
	found.TransferTransactionID = &counterpartID
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	d.repo.On("TransitionStatus", txCtx, f.budgetID, f.txnID,
		model.TransactionStatusUnapproved, model.TransactionStatusRejected).Return(true, nil).Once()
	d.repo.On("TransitionStatus", txCtx, f.budgetID, counterpartID,
		model.TransactionStatusUnapproved, model.TransactionStatusRejected).Return(false, nil).Once()

	require.Error(t, errOf(svc.UpdateStatus(f.ctx, f.txnID, model.TransactionStatusRejected, nil)))
	d.assertExpectations(t)
}

func TestBulkApproveChecksEveryVersionBeforeWriting(t *testing.T) {
	svc, d, f := setupTxn()
	err := svc.BulkApprove(f.ctx, map[uuid.UUID]int64{uuid.New(): 1, f.txnID: 2})
	require.True(t, errs.HasCode(err, errs.CodeTransactionVersionConflict))
	assert.Equal(t, onceRolledBack, d.dbTxn.counts())
	d.assertExpectations(t)
}

func TestBulkApproveUsesOneTransaction(t *testing.T) {
	svc, d, f := setupTxn()
	ids := map[uuid.UUID]int64{f.txnID: 1, uuid.New(): 1}
	for id := range ids {
		found := f.pendingTxn()
		found.ID = id
		d.repo.On("GetById", txCtx, f.budgetID, id).Return(&found, nil).Once()
		d.cipher.On("GetByTransactionID", txCtx, f.budgetID, id).Return(nil, repository.ErrNotFound).Once()
		d.repo.On("TransitionStatus", txCtx, f.budgetID, id, model.TransactionStatusUnapproved, model.TransactionStatusApproved).Return(true, nil).Once()
	}
	require.NoError(t, svc.BulkApprove(f.ctx, ids))
	assert.Equal(t, onceCommitted, d.dbTxn.counts())
	d.assertExpectations(t)
}

func TestBulkApproveRefreshesMemoryOnlyOnCommit(t *testing.T) {
	for _, tt := range []struct {
		name       string
		moveSecond bool
	}{
		{"committed", true},
		{"second payment changed", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc, d, f := setupTxn()
			payments, receipts := &countingBroker{}, &countingBroker{}
			svc.Feedback.broker = payments
			svc.Feedback.receipts = ReceiptMemory{Reads: &receiptStore{read: &model.ReceiptRead{}}, Broker: receipts}
			ids := []uuid.UUID{{1}, {2}}
			for i, id := range ids {
				found := f.pendingTxn()
				found.ID = id
				d.repo.On("GetById", txCtx, f.budgetID, id).Return(&found, nil).Once()
				d.cipher.On("GetByTransactionID", txCtx, f.budgetID, id).
					Return(&model.CipherPredictionRecord{TransactionID: id}, nil).Once()
				d.repo.On("TransitionStatus", txCtx, f.budgetID, id, model.TransactionStatusUnapproved, model.TransactionStatusApproved).
					Return(i == 0 || tt.moveSecond, nil).Once()
			}
			err := svc.BulkApprove(f.ctx, map[uuid.UUID]int64{ids[0]: 1, ids[1]: 1})
			if tt.moveSecond {
				require.NoError(t, err)
				require.Equal(t, 1, payments.queued, "the payments share a job")
				require.Equal(t, 2, receipts.queued, "each receipt has its own job")
			} else {
				require.Error(t, err)
				require.Zero(t, payments.queued)
				require.Zero(t, receipts.queued)
			}
			d.assertExpectations(t)
		})
	}
}

func TestTxnUpdateStatus_ApprovingNeverEmbeds(t *testing.T) {
	for name, prediction := range map[string]model.CipherPredictionRecord{
		"found by vector": {Source: model.PredictionSourceVector},
		"found by LLM":    {Source: model.PredictionSourceLLM, ExtractedPayee: new("amazon marketplace")},
	} {
		t.Run(name, func(t *testing.T) {
			svc, d, f := setupTxn()
			found := f.pendingTxn()
			d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
			d.cipher.On("GetByTransactionID", txCtx, f.budgetID, f.txnID).Return(&prediction, nil).Once()
			d.repo.On("TransitionStatus", txCtx, f.budgetID, f.txnID,
				model.TransactionStatusUnapproved, model.TransactionStatusApproved).Return(true, nil).Once()

			require.NoError(t, errOf(svc.UpdateStatus(f.ctx, f.txnID, model.TransactionStatusApproved, nil)))
			d.client.AssertNotCalled(t, "GenerateTransactionEmbedding", mock.Anything, mock.Anything)
			d.assertExpectations(t)
		})
	}
}

func TestTxnUpdateStatus_ApprovalRefusals(t *testing.T) {
	for _, tt := range []struct {
		name          string
		edit          func(*model.Transaction)
		lookupErr     error
		missing       bool
		noPredictions bool
		predictionErr error
		code          errs.Code
	}{
		{name: "lookup fails", lookupErr: assert.AnError, code: errs.CodeTransactionLookupFailed},
		{name: "not found", missing: true, code: errs.CodeTransactionLookupFailed},
		{name: "no prediction repository", noPredictions: true, code: errs.CodeInternalError},
		{name: "prediction lookup fails", predictionErr: assert.AnError, code: errs.CodeTransactionLookupFailed},
		{name: "no payee", edit: func(t *model.Transaction) { t.PayeeID = nil }, code: errs.CodeInvalidArgument},
		{name: "no category", edit: func(t *model.Transaction) { t.CategoryID = nil }, code: errs.CodeInvalidArgument},
		{name: "no bank text", edit: func(t *model.Transaction) { t.RawBankText = nil }, code: errs.CodeInvalidArgument},
		{
			name: "blank bank text",
			edit: func(t *model.Transaction) { t.RawBankText = new("  ") },
			code: errs.CodeInvalidArgument,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc, d, f := setupTxn()
			txn := f.pendingTxn()
			if tt.edit != nil {
				tt.edit(&txn)
			}
			if txn.CategoryID == nil {
				f.expectDependencies(d)
			}
			found := &txn
			if tt.missing || tt.lookupErr != nil {
				found = nil
			}
			d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(found, tt.lookupErr).Once()
			switch {
			case found == nil:
			case tt.noPredictions:
				svc.Feedback.predictions = nil
			default:
				d.cipher.On("GetByTransactionID", txCtx, f.budgetID, f.txnID).
					Return(&model.CipherPredictionRecord{}, tt.predictionErr).Once()
			}

			_, err := svc.UpdateStatus(f.ctx, f.txnID, model.TransactionStatusApproved, nil)

			assert.Equal(t, tt.code, appCode(t, err))
			d.assertExpectations(t)
		})
	}
}

// Linking two entries as a transfer clears their categories, and a category
// isn't allowed there, so approving a predicted one can't ask for it.
func TestTxnUpdateStatus_PredictedTransferWithoutCategory(t *testing.T) {
	for _, tt := range []struct {
		otherType string
		approves  bool
	}{{"savings", true}, {"loan", false}} {
		t.Run(tt.otherType, func(t *testing.T) {
			svc, d, f := setupTxn()
			broker := &countingBroker{}
			svc.Feedback.broker = broker

			other, otherHalf := uuid.New(), uuid.New()
			pending := f.pendingTxn()
			pending.CategoryID = nil
			pending.RawBankText = nil
			pending.TransferAccountID, pending.TransferTransactionID = &other, &otherHalf
			d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&pending, nil).Once()
			d.cipher.On("GetByTransactionID", txCtx, f.budgetID, f.txnID).
				Return(&model.CipherPredictionRecord{TransactionID: f.txnID}, nil).Once()
			f.payee.TransferAccountID = &other
			f.expectDependencies(d)
			d.account.On("GetById", txCtx, f.budgetID, other).Return(&model.Account{ID: other, Type: tt.otherType}, nil).Once()
			if tt.approves {
				d.repo.On("LockTransferAccounts", txCtx, f.budgetID, []uuid.UUID{f.accountID, other}).Return(nil).Once()
				for _, id := range []uuid.UUID{f.txnID, otherHalf} {
					d.repo.On("TransitionStatus", txCtx, f.budgetID, id,
						model.TransactionStatusUnapproved, model.TransactionStatusApproved).Return(true, nil).Once()
				}
			}

			_, err := svc.UpdateStatus(f.ctx, f.txnID, model.TransactionStatusApproved, nil)

			if tt.approves {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, "category is required")
			}
			assert.Equal(t, 0, broker.queued)
			d.assertExpectations(t)
		})
	}
}
