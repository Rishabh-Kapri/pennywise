package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestTxnLearnMapping_WritesRuleAndEmbeddingInOneTransaction(t *testing.T) {
	svc, d, f := setupTxn()
	txn := f.pendingTxn()

	d.client.On("GenerateTransactionEmbedding", outsideTx, TransactionEmbeddingRequest{RawBankText: *txn.RawBankText, Amount: -250}).
		Return(&TransactionEmbeddingResponse{MatchString: "blue tokai", EmbeddingText: "debit blue tokai", Embedding: "[0.25, 0.5]"}, nil).Once()
	d.payeeRule.On("CreatePayeeRule", txCtx, mock.MatchedBy(func(r model.PayeeRule) bool {
		return r.BudgetID == f.budgetID && r.MatchString == "blue tokai" && r.PayeeID == f.payeeID
	})).Return(nil).Once()
	d.embedding.On("Upsert", txCtx, mock.Anything, []float64{0.25, 0.5}).Return(nil).Once()
	d.cipher.On("MarkLearned", txCtx, f.budgetID, f.txnID).Return(nil).Once()

	require.NoError(t, svc.Backfill.learnAndRecord(f.ctx, f.budgetID, txn))

	assert.Equal(t, onceCommitted, d.dbTxn.counts())
	d.assertExpectations(t)
}

// A mock call without an expectation fails the test, so these also check that
// nothing is marked learned, and that no rule is saved without its embedding.
func TestTxnLearnMapping_FailureIsRecorded(t *testing.T) {
	for name, tc := range map[string]struct {
		embedding string
		opened    txCounts
	}{
		"saving the embedding rolls back the rule": {"[0.25]", onceRolledBack},
		"an unreadable embedding opens nothing":    {"not-a-vector", txCounts{}},
	} {
		t.Run(name, func(t *testing.T) {
			svc, d, f := setupTxn()
			d.client.On("GenerateTransactionEmbedding", mock.Anything, mock.Anything).
				Return(&TransactionEmbeddingResponse{MatchString: "blue tokai", Embedding: tc.embedding}, nil).Once()
			if tc.opened != (txCounts{}) {
				d.payeeRule.On("CreatePayeeRule", txCtx, mock.Anything).Return(nil).Once()
				d.embedding.On("Upsert", txCtx, mock.Anything, mock.Anything).Return(errors.New("vector dim mismatch")).Once()
			}
			d.cipher.On("MarkLearnFailed", outsideTx, f.budgetID, f.txnID,
				mock.MatchedBy(func(reason string) bool { return reason != "" })).Return(nil).Once()

			require.Error(t, svc.Backfill.learnAndRecord(f.ctx, f.budgetID, f.pendingTxn()))

			assert.Equal(t, tc.opened, d.dbTxn.counts())
			d.assertExpectations(t)
		})
	}
}

// expectPending is what Start reads first: a page of candidates and the stats.
func (f txnFixture) expectPending(d *txnSvcDeps, limit int, retryFailed bool, stats model.LearningStats, texts map[uuid.UUID]string) {
	page := []model.LearningCandidate{}
	for id, text := range texts {
		page = append(page, model.LearningCandidate{
			TransactionID: id, PayeeID: &f.payeeID, CategoryID: &f.categoryID, Amount: -450, RawBankText: text,
		})
	}
	d.cipher.On("ListPendingLearning", mock.Anything, f.budgetID, limit, retryFailed).Return(page, nil).Once()
	d.cipher.On("LearningStats", mock.Anything, f.budgetID).Return(stats, nil).Once()
}

func TestBackfillLearningRunsInBackgroundAndRecordsFailures(t *testing.T) {
	svc, d, f := setupTxn()
	failing := uuid.New()
	// Default limit applies when the request leaves it unset.
	f.expectPending(d, defaultLearningBackfillLimit, false, model.LearningStats{Total: 10, Learned: 8, Pending: 2, Failed: 1},
		map[uuid.UUID]string{f.txnID: "paid to grocery store", failing: "paid broken merchant"})

	finished := make(chan struct{}, 2)
	finish := func(mock.Arguments) { finished <- struct{}{} }
	d.client.On("GenerateTransactionEmbedding", mock.Anything, TransactionEmbeddingRequest{RawBankText: "paid to grocery store", Amount: -450}).
		Return(&TransactionEmbeddingResponse{MatchString: "grocery store", Embedding: "[0.1,0.2]"}, nil).Once()
	d.payeeRule.On("CreatePayeeRule", mock.Anything, mock.Anything).Return(nil).Once()
	d.embedding.On("Upsert", mock.Anything, mock.Anything, []float64{0.1, 0.2}).Return(nil).Once()
	d.cipher.On("MarkLearned", mock.Anything, f.budgetID, f.txnID).Return(nil).Run(finish).Once()

	// The other fails upstream: the run must continue and record why.
	d.client.On("GenerateTransactionEmbedding", mock.Anything, TransactionEmbeddingRequest{RawBankText: "paid broken merchant", Amount: -450}).
		Return(nil, errors.New("ollama unreachable")).Once()
	d.cipher.On("MarkLearnFailed", mock.Anything, f.budgetID, failing, mock.MatchedBy(func(reason string) bool {
		return strings.Contains(reason, "ollama unreachable")
	})).Return(nil).Run(finish).Once()

	result, err := svc.Backfill.Start(f.ctx, model.LearningBackfillRequest{})

	// The call returns immediately; the work is still going.
	require.NoError(t, err)
	require.Equal(t, model.LearningBackfillResult{Started: true, Running: true, Queued: 2, Remaining: 2}, *result)
	require.Eventually(t, func() bool { return len(finished) == 2 }, 2*time.Second, time.Millisecond)
	d.assertExpectations(t)
}

// A second request while a run is in flight must not queue the same page twice:
// the items are the same and each one costs two LLM round-trips.
func TestBackfillLearningSingleFlights(t *testing.T) {
	svc, d, f := setupTxn()
	svc.Backfill.running.Store(true)
	f.expectPending(d, defaultLearningBackfillLimit, false, model.LearningStats{Pending: 1},
		map[uuid.UUID]string{f.txnID: "paid to grocery store"})

	result, err := svc.Backfill.Start(f.ctx, model.LearningBackfillRequest{})

	require.NoError(t, err)
	require.Equal(t, model.LearningBackfillResult{Running: true, Remaining: 1}, *result)
	d.assertExpectations(t)
}

func TestBackfillLearningClampsLimit(t *testing.T) {
	svc, d, f := setupTxn()
	f.expectPending(d, maxLearningBackfillLimit, true, model.LearningStats{}, nil)

	// Nothing pending: no run starts, and the caller is told so.
	result, err := svc.Backfill.Start(f.ctx, model.LearningBackfillRequest{Limit: 5000, RetryFailed: true})

	require.NoError(t, err)
	require.Equal(t, model.LearningBackfillResult{}, *result)
	d.assertExpectations(t)
}

func TestLearningStatusReportsRunning(t *testing.T) {
	svc, d, f := setupTxn()
	svc.Backfill.running.Store(true)
	stats := model.LearningStats{Total: 3, Learned: 1, Pending: 2}
	d.cipher.On("LearningStats", mock.Anything, f.budgetID).Return(stats, nil).Once()

	got, err := svc.Backfill.Status(f.ctx)

	require.NoError(t, err)
	stats.Running = true
	require.Equal(t, stats, got)
}
