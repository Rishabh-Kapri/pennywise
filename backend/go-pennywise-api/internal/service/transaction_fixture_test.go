package service

import (
	"context"
	"sync"
	"testing"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// These tests pin down the transaction boundary of the transaction service:
// which calls run inside repository.DBTxn.Do, that a failure anywhere in the
// unit of work rolls the whole unit back, and that nested units join instead of
// opening a second transaction.

type txMarker struct{}

// inTx reports whether ctx was handed out by recordingDBTxn.Do.
func inTx(ctx context.Context) bool {
	v, _ := ctx.Value(txMarker{}).(bool)
	return v
}

// recordingDBTxn behaves like the Postgres DBTxn (join when ctx already carries
// a transaction, commit on nil, roll back on error) and records what happened.
type recordingDBTxn struct {
	txCounts
	mu       sync.Mutex
	beginErr error
}

func (r *recordingDBTxn) Do(ctx context.Context, fn func(ctx context.Context) error) error {
	if inTx(ctx) {
		return fn(ctx)
	}
	r.mu.Lock()
	if r.beginErr != nil {
		r.mu.Unlock()
		return r.beginErr
	}
	r.begun++
	r.mu.Unlock()

	err := fn(context.WithValue(ctx, txMarker{}, true))

	r.mu.Lock()
	defer r.mu.Unlock()
	if err != nil {
		r.rolledBack++
	} else {
		r.committed++
	}
	return err
}

// txCounts is what became of the transactions a call opened.
type txCounts struct{ begun, committed, rolledBack int }

var (
	onceCommitted  = txCounts{begun: 1, committed: 1}
	onceRolledBack = txCounts{begun: 1, rolledBack: 1}
)

func (r *recordingDBTxn) counts() txCounts {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.txCounts
}

// txCtx / outsideTx match the ctx argument of a mocked repository call.
var (
	txCtx     = mock.MatchedBy(func(ctx context.Context) bool { return inTx(ctx) })
	outsideTx = mock.MatchedBy(func(ctx context.Context) bool { return !inTx(ctx) })
)

// fakeGeocoder answers Reverse with a fixed name or error.
type fakeGeocoder struct {
	name  string
	err   error
	calls int
}

func (g *fakeGeocoder) Reverse(context.Context, float64, float64) (string, error) {
	g.calls++
	return g.name, g.err
}

func (g *fakeGeocoder) Search(context.Context, string, int, *Coords) ([]PlaceResult, error) {
	return nil, nil
}

type txnSvcDeps struct {
	dbTxn     *recordingDBTxn
	repo      *mockTransactionRepo
	budget    *mockBudgetRepo
	account   *mockAccountRepo
	payee     *mockPayeeRepo
	cipher    *mockCipherPredictionRepo
	payeeRule *mockPayeeRuleRepo
	embedding *mockTransactionEmbeddingRepo
	client    *mockCipherClient
	category  *mockCategoryRepo
	geo       *fakeGeocoder
}

// testTransactions are the services wired together, with every method at hand.
type testTransactions struct {
	Transactions
	*TransactionQueries
	*TransactionWriter
	*TransactionReview
	*TransactionLocations
	*TransactionDeletion
}

func newTestTransactions(d TransactionDeps) testTransactions {
	s := NewTransactions(d)
	return testTransactions{
		Transactions:         s,
		TransactionQueries:   s.Queries,
		TransactionWriter:    s.Writer,
		TransactionReview:    s.Review,
		TransactionLocations: s.Locations,
		TransactionDeletion:  s.Deletion,
	}
}

func newTxnSvc() (testTransactions, *txnSvcDeps) {
	d := &txnSvcDeps{
		dbTxn:     &recordingDBTxn{},
		repo:      &mockTransactionRepo{},
		budget:    &mockBudgetRepo{},
		account:   &mockAccountRepo{},
		payee:     &mockPayeeRepo{},
		cipher:    &mockCipherPredictionRepo{},
		payeeRule: &mockPayeeRuleRepo{},
		embedding: &mockTransactionEmbeddingRepo{},
		client:    &mockCipherClient{},
		category:  &mockCategoryRepo{},
		geo:       &fakeGeocoder{name: "Blue Tokai, Indiranagar"},
	}
	svc := newTestTransactions(TransactionDeps{
		Transactions: d.repo,
		Budgets:      d.budget,
		Accounts:     d.account,
		Payees:       d.payee,
		Predictions:  d.cipher,
		PayeeRules:   d.payeeRule,
		Embeddings:   d.embedding,
		Cipher:       d.client,
		Categories:   d.category,
		Geocode:      d.geo,
		Tx:           d.dbTxn,
	})
	// Every category the tests use is a live category of the budget.
	d.category.On("GetByIdSimplified", mock.Anything, mock.Anything, mock.Anything).
		Return(&model.Category{}, nil).Maybe()
	return svc, d
}

func (d *txnSvcDeps) assertExpectations(t *testing.T) {
	t.Helper()
	d.repo.AssertExpectations(t)
	d.budget.AssertExpectations(t)
	d.account.AssertExpectations(t)
	d.payee.AssertExpectations(t)
	d.cipher.AssertExpectations(t)
	d.payeeRule.AssertExpectations(t)
	d.embedding.AssertExpectations(t)
	d.client.AssertExpectations(t)
}

type txnFixture struct {
	ctx        context.Context
	budgetID   uuid.UUID
	txnID      uuid.UUID
	accountID  uuid.UUID
	payeeID    uuid.UUID
	categoryID uuid.UUID
	inflowID   uuid.UUID
	budget     *model.Budget
	account    *model.Account
	payee      *model.Payee
}

func newTxnFixture() txnFixture {
	f := txnFixture{
		budgetID:   uuid.New(),
		txnID:      uuid.New(),
		accountID:  uuid.New(),
		payeeID:    uuid.New(),
		categoryID: uuid.New(),
		inflowID:   uuid.New(),
	}
	f.ctx = utils.WithBudgetID(context.Background(), f.budgetID)
	f.budget = &model.Budget{ID: f.budgetID, Metadata: model.BudgetMetadata{InflowCategoryID: f.inflowID}}
	f.account = &model.Account{ID: f.accountID, Type: "checking"}
	f.payee = &model.Payee{ID: f.payeeID}
	return f
}

func (f txnFixture) txn() model.Transaction {
	return model.Transaction{
		BudgetID:   f.budgetID,
		AccountID:  &f.accountID,
		PayeeID:    &f.payeeID,
		CategoryID: &f.categoryID,
		Amount:     -250,
		Date:       "2026-10-12",
	}
}

// expectDependencies sets up the budget/account/payee reads, all inside the tx.
func (f txnFixture) expectDependencies(d *txnSvcDeps) {
	d.budget.On("GetById", txCtx, f.budgetID).Return(f.budget, nil).Once()
	d.account.On("GetById", txCtx, f.budgetID, f.accountID).Return(f.account, nil).Once()
	d.payee.On("GetById", txCtx, f.budgetID, f.payeeID).Return(f.payee, nil).Once()
}

func appCode(t *testing.T, err error) errs.Code {
	t.Helper()
	var appErr *errs.Error
	require.ErrorAs(t, err, &appErr)
	return appErr.Code
}

// setupTxn is the usual start of a test: the services, their mocks and a fixture.
func setupTxn() (testTransactions, *txnSvcDeps, txnFixture) {
	svc, d := newTxnSvc()
	return svc, d, newTxnFixture()
}

// stored is f.txn() as the database has it.
func (f txnFixture) stored(status model.TransactionStatus) model.Transaction {
	txn := f.txn()
	txn.ID = f.txnID
	txn.Status = status
	return txn
}

// errOf drops the version Update and UpdateStatus return, for assertions that
// only look at the error.
func errOf(_ int64, err error) error { return err }

// countingBroker counts queued jobs, to check learning is queued exactly once.
type countingBroker struct {
	job.Broker
	queued int
}

func (b *countingBroker) Enqueue(context.Context, string, []byte, ...job.EnqueueOption) (job.EnqueueResult, error) {
	b.queued++
	return job.EnqueueResult{JobID: uuid.New()}, nil
}

// pendingTxn is a pipeline transaction waiting for review, with bank text.
func (f txnFixture) pendingTxn() model.Transaction {
	raw := "Rs 250 debited at BLUE TOKAI"
	txn := f.stored(model.TransactionStatusUnapproved)
	txn.RawBankText = &raw
	return txn
}
