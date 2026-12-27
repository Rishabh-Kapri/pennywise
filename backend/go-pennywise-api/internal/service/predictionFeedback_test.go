package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestTxnPredictionConfirmed(t *testing.T) {
	txn := func(s model.TransactionStatus) *model.Transaction { return &model.Transaction{Status: s} }
	tests := []struct {
		name     string
		old, new *model.Transaction
		want     bool
	}{
		{"unapproved to approved", txn(model.TransactionStatusUnapproved), txn(model.TransactionStatusApproved), true},
		{"approved re-saved", txn(model.TransactionStatusApproved), txn(model.TransactionStatusApproved), false},
		{"manual to approved", txn(model.TransactionStatusManual), txn(model.TransactionStatusApproved), false},
		{"unapproved to rejected", txn(model.TransactionStatusUnapproved), txn(model.TransactionStatusRejected), false},
		{"no old", nil, txn(model.TransactionStatusApproved), false},
		{"no new", txn(model.TransactionStatusUnapproved), nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, predictionConfirmed(tt.old, tt.new))
		})
	}
}

func TestTxnLearnFromEdit(t *testing.T) {
	f := newTxnFixture()
	newCategory := uuid.New()
	oldTxn := f.stored("")
	newTxn := oldTxn
	newTxn.CategoryID = &newCategory // a correction
	learn := func(svc testTransactions) (*model.Transaction, error) {
		return svc.Feedback.learnFromEdit(f.ctx, f.budgetID, &oldTxn, &newTxn)
	}

	t.Run("no prediction repository configured", func(t *testing.T) {
		svc, _ := newTxnSvc()
		svc.Feedback.predictions = nil

		learned, err := learn(svc)
		require.NoError(t, err)
		assert.Nil(t, learned)
	})

	t.Run("prediction not found is not an error", func(t *testing.T) {
		svc, d := newTxnSvc()
		d.cipher.On("GetByTransactionID", mock.Anything, f.budgetID, f.txnID).Return(nil, repository.ErrNotFound).Once()

		learned, err := learn(svc)
		require.NoError(t, err)
		assert.Nil(t, learned)
		d.cipher.AssertNotCalled(t, "MarkUserCorrected", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("lookup failure is wrapped", func(t *testing.T) {
		svc, d := newTxnSvc()
		d.cipher.On("GetByTransactionID", mock.Anything, f.budgetID, f.txnID).Return(nil, errors.New("boom")).Once()

		_, err := learn(svc)

		assert.Equal(t, errs.CodeTransactionLookupFailed, appCode(t, err))
	})

	t.Run("correction is recorded and queued for learning with the stored bank text", func(t *testing.T) {
		svc, d := newTxnSvc()
		raw := "Rs 250 debited at BLUE TOKAI"
		oldTxn := oldTxn
		oldTxn.RawBankText = &raw
		d.cipher.On("GetByTransactionID", mock.Anything, f.budgetID, f.txnID).
			Return(&model.CipherPredictionRecord{TransactionID: f.txnID}, nil).Once()
		d.cipher.On("MarkUserCorrected", mock.Anything, f.budgetID, f.txnID, &f.payeeID, &newCategory).Return(nil).Once()

		queued, err := svc.Feedback.learnFromEdit(f.ctx, f.budgetID, &oldTxn, &newTxn)

		require.NoError(t, err)
		require.NotNil(t, queued)
		assert.Equal(t, &raw, queued.RawBankText)
		assert.Equal(t, &newCategory, queued.CategoryID)
		d.cipher.AssertExpectations(t)
	})

	t.Run("recording the correction fails", func(t *testing.T) {
		svc, d := newTxnSvc()
		d.cipher.On("GetByTransactionID", mock.Anything, f.budgetID, f.txnID).
			Return(&model.CipherPredictionRecord{TransactionID: f.txnID}, nil).Once()
		d.cipher.On("MarkUserCorrected", mock.Anything, f.budgetID, f.txnID, mock.Anything, mock.Anything).
			Return(errors.New("boom")).Once()

		_, err := learn(svc)

		assert.Equal(t, errs.CodeTransactionUpdateFailed, appCode(t, err))
	})
}

func TestTxnLearnFromTransaction_DoesNotEmbed(t *testing.T) {
	svc, d, f := setupTxn()
	txn := f.pendingTxn()

	svc.Feedback.LearnFromTransaction(f.ctx, txn)

	d.client.AssertNotCalled(t, "GenerateTransactionEmbedding", mock.Anything, mock.Anything)
}

func TestTransactionMappingChanged(t *testing.T) {
	payee, otherPayee, category, otherCategory := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	mapped := func(payee, category *uuid.UUID) *model.Transaction {
		return &model.Transaction{PayeeID: payee, CategoryID: category}
	}
	for _, tt := range []struct {
		name     string
		old, new *model.Transaction
		want     bool
	}{
		{name: "both_nil"},
		{name: "old_nil", new: &model.Transaction{}},
		{name: "new_nil", old: &model.Transaction{}},
		{name: "same_payee_same_category", old: mapped(&payee, &category), new: mapped(&payee, &category)},
		{name: "different_payee", old: mapped(&payee, &category), new: mapped(&otherPayee, &category), want: true},
		{name: "different_category", old: mapped(&payee, &category), new: mapped(&payee, &otherCategory), want: true},
		{name: "old_payee_nil_new_payee_set", old: mapped(nil, &category), new: mapped(&payee, &category), want: true},
		{name: "both_payees_nil_same_category", old: mapped(nil, &category), new: mapped(nil, &category)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, transactionMappingChanged(tt.old, tt.new))
		})
	}
}

type learnBroker struct {
	job.Broker
	jobType string
	opts    job.EnqueueOptions
	payload []byte
}

func (b *learnBroker) Enqueue(
	_ context.Context, jobType string, payload []byte, opts ...job.EnqueueOption,
) (job.EnqueueResult, error) {
	resolved, err := job.ResolveEnqueueOptions(jobType, payload, opts...)
	if err != nil {
		return job.EnqueueResult{}, err
	}
	b.jobType, b.opts, b.payload = jobType, resolved, payload
	return job.EnqueueResult{JobID: uuid.New()}, nil
}

func TestQueueAliasConfirm(t *testing.T) {
	payee, category, budget := uuid.New(), uuid.New(), uuid.New()
	txn := model.Transaction{ID: uuid.New(), PayeeID: &payee, CategoryID: &category}

	broker := &learnBroker{}
	ctx := utils.WithBudgetID(context.Background(), budget)
	svc := newTestTransactions(TransactionDeps{Broker: broker})
	svc.Feedback.LearnFromTransaction(ctx, txn)

	if broker.jobType != model.JobTypeTransactionLearn || broker.opts.Queue != model.QueuePennywise ||
		broker.opts.BudgetID == nil || *broker.opts.BudgetID != budget {
		t.Fatalf("queued %s with %+v", broker.jobType, broker.opts)
	}
	var got model.TransactionLearnPayload
	require.NoError(t, json.Unmarshal(broker.payload, &got))
	if !got.Confirmed || got.TransactionID != txn.ID || got.PayeeID != payee || *got.CategoryID != category {
		t.Fatalf("payload = %+v", got)
	}

	// No payee, or no queue: nothing to do.
	broker = &learnBroker{}
	svc = newTestTransactions(TransactionDeps{Broker: broker})
	svc.Feedback.LearnFromTransaction(ctx, model.Transaction{ID: uuid.New()})
	if broker.jobType != "" {
		t.Fatalf("queued %s without a payee", broker.jobType)
	}
	newTestTransactions(TransactionDeps{}).Feedback.LearnFromTransaction(ctx, txn)
}
