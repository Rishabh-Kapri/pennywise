package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

func TestCheckOpen(t *testing.T) {
	budget, closed, open, other := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	const manual, rejected, pending = model.TransactionStatusManual, model.TransactionStatusRejected, model.TransactionStatusUnapproved
	txn := func(account uuid.UUID, to *uuid.UUID, amount float64, status model.TransactionStatus) model.Transaction {
		return model.Transaction{AccountID: &account, TransferAccountID: to, Amount: amount, Status: status}
	}
	in, transfer := txn(closed, nil, -100, manual), txn(open, &closed, -100, manual)
	tests := []struct {
		name    string
		before  *model.Transaction
		after   model.Transaction
		refused bool
	}{
		{"new expense in it", nil, in, true},
		{"new transfer to it", nil, transfer, true},
		{"new transfer from it", nil, txn(closed, &open, -100, manual), true},
		{"new transfer elsewhere", nil, txn(open, &other, -100, manual), false},
		{"its history, unchanged money", &in, in, false},
		{"its transfer, unchanged money", &transfer, transfer, false},
		{"another amount", &in, txn(closed, nil, -150, manual), true},
		{"another amount on the open side", &transfer, txn(open, &closed, -150, manual), true},
		{"moved to it", new(txn(open, nil, -100, manual)), in, true},
		{"made a transfer to it", new(txn(open, nil, -100, manual)), transfer, true},
		{"moved out of it", &in, txn(open, nil, -100, manual), false},
		{"no longer a transfer to it", &transfer, txn(open, nil, -100, manual), false},
		{"the open side moves to another open account", &transfer, txn(other, &closed, -100, manual), false},
		{"the direction flips", &transfer, txn(closed, &open, -100, manual), true},
		{"restored after a rejection", new(txn(closed, nil, -100, rejected)), txn(closed, nil, -100, pending), true},
		{"a rejected one gets a note", new(txn(closed, nil, -100, rejected)), txn(closed, nil, -100, rejected), false},
		{"rejected", new(txn(closed, nil, -100, pending)), txn(closed, nil, -100, rejected), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			accounts := &mockAccountRepo{closed: []model.Account{{ID: closed, Name: "Retired wallet", Closed: true}}}
			err := transactionRules{accounts: accounts}.checkOpen(context.Background(), budget, tt.before, tt.after)
			if !tt.refused {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, ErrAccountClosed)
			assert.Equal(t, errs.CodeInvalidArgument, appCode(t, err), "handlers answer it with 400")
			assert.ErrorContains(t, err, "Retired wallet is closed: reopen it or choose another account")
		})
	}
}

// closeAccount makes the fixture's account closed.
func (f txnFixture) closeAccount(d *txnSvcDeps) {
	f.account.Name, f.account.Closed = "Retired wallet", true
	d.account.closed = []model.Account{*f.account}
}

func TestClosedAccount_WritesNothing(t *testing.T) {
	t.Run("create", func(t *testing.T) {
		svc, d, f := setupTxn()
		f.closeAccount(d)
		f.expectDependencies(d)
		_, err := svc.TransactionWriter.Create(f.ctx, f.txn())
		require.ErrorIs(t, err, ErrAccountClosed)
		assert.Equal(t, onceRolledBack, d.dbTxn.counts())
		d.assertExpectations(t) // no Create was expected, so one would have panicked
	})
	t.Run("edit", func(t *testing.T) {
		svc, d, f := setupTxn()
		f.closeAccount(d)
		found := f.stored(model.TransactionStatusManual)
		d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
		f.expectDependencies(d)
		edited := f.txn()
		edited.Amount = -400
		require.ErrorIs(t, errOf(svc.Update(f.ctx, f.txnID, edited, nil)), ErrAccountClosed)
		assert.Equal(t, onceRolledBack, d.dbTxn.counts())
		d.assertExpectations(t)
	})
	t.Run("restore from rejected", func(t *testing.T) {
		svc, d, f := setupTxn()
		f.closeAccount(d)
		found := f.stored(model.TransactionStatusRejected)
		d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
		require.ErrorIs(t, errOf(svc.UpdateStatus(f.ctx, f.txnID, model.TransactionStatusUnapproved, nil)), ErrAccountClosed)
		d.assertExpectations(t)
	})
}

func TestClosedAccount_NotesStillSave(t *testing.T) {
	svc, d, f := setupTxn()
	f.closeAccount(d)
	found := f.stored(model.TransactionStatusManual)
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(&found, nil).Once()
	f.expectDependencies(d)
	d.repo.On("Update", txCtx, f.budgetID, f.txnID, mock.MatchedBy(func(t model.Transaction) bool {
		return t.Note == "kept the bill"
	})).Return(nil).Once()
	edited := f.txn()
	edited.Note = "kept the bill"
	require.NoError(t, errOf(svc.Update(f.ctx, f.txnID, edited, nil)))
	d.assertExpectations(t)
}

// A job that runs again after the account closed finds what it saved before.
func TestClosedAccount_DedupedRetryFindsItsPayment(t *testing.T) {
	for name, saved := range map[string]*model.Transaction{"saved before": {ID: uuid.New()}, "never saved": nil} {
		t.Run(name, func(t *testing.T) {
			svc, d, f := setupTxn()
			f.closeAccount(d)
			f.expectDependencies(d)
			txn := f.txn()
			txn.DedupeHash = new("hash")
			d.repo.On("FindByDedupeHash", txCtx, f.budgetID, "hash").Return(saved, nil).Once()
			got, created, err := svc.CreateDeduped(f.ctx, txn)
			assert.False(t, created)
			if saved == nil {
				require.ErrorIs(t, err, ErrAccountClosed)
			} else {
				require.NoError(t, err)
				assert.Equal(t, saved.ID, got.ID)
			}
			d.assertExpectations(t)
		})
	}
}

// The message isn't lost and its job doesn't fail: a person decides.
func TestClosedAccount_MessageWaitsForAPerson(t *testing.T) {
	account := &model.Account{ID: uuid.New(), Name: "Retired wallet", Closed: true}
	f := newCreateFixture(account, true)
	f.transactions.err = accountClosed(*account)
	p := createPayload()
	p.AccountID = &account.ID

	res := f.create(t, p)

	assert.Equal(t, "Retired wallet is closed, so reopen it or choose another account or payee.", res.ClosedAccount)
	assert.Empty(t, res.TransactionIDs)
	assert.Nil(t, res.Learn)
	assert.Empty(t, f.sources.recorded)
	assert.Empty(t, f.notifier.events)
}

func TestClosedAccount_BillWaitsForItsOwner(t *testing.T) {
	s, w, ctx := newBills()
	added, err := s.Add(ctx, uuid.New(), []ScanPage{{Name: "a.png", Data: pngFile(t, 4, 4)}})
	require.NoError(t, err)
	w.bill.Receipt = &model.Receipt{Currency: "INR", Shop: "Corner Shop", Date: time.Now().Format(time.DateOnly), Total: 60,
		Items: []model.ReceiptItem{{Name: "rice", Amount: 60, CategoryID: new(uuid.New())}}}
	w.createErr = accountClosed(model.Account{Name: "Retired wallet"})

	require.NoError(t, s.Save(ctx, added.ID), "an error would retry the job")

	view, err := s.viewOwn(ctx, added.ID)
	require.NoError(t, err)
	assert.Equal(t, model.ReceiptUploadWaiting, view.Status)
	assert.Contains(t, view.Problem, "is closed")
	assert.Empty(t, w.attached)
}

// closedRules is one due rule whose bookings are refused.
type closedRules struct {
	repository.RecurringTransactionRepository
	rule   model.RecurringTransaction
	paused []uuid.UUID
	saved  []model.RecurringTransaction
}

func (f *closedRules) GetDue(context.Context, string, *uuid.UUID, string) ([]model.RecurringTransaction, error) {
	return []model.RecurringTransaction{f.rule}, nil
}
func (f *closedRules) MarkRun(context.Context, model.RecurringTransaction, model.Date) (bool, error) {
	return true, nil
}
func (f *closedRules) Pause(_ context.Context, _, id uuid.UUID) error {
	f.paused = append(f.paused, id)
	return nil
}
func (f *closedRules) Create(_ context.Context, _ uuid.UUID, r model.RecurringTransaction) (*model.RecurringTransaction, error) {
	f.saved = append(f.saved, r)
	return &r, nil
}

type closedBookings struct{ err error }

func (s closedBookings) ValidateBooking(context.Context, model.Transaction) error { return s.err }
func (s closedBookings) Create(context.Context, model.Transaction) ([]model.Transaction, error) {
	return nil, s.err
}

func TestClosedAccount_RecurringRuleIsPausedNotRetried(t *testing.T) {
	f := newTxnFixture()
	repo := &closedRules{rule: monthlyRule("2026-01-15", 15)}
	db := &recordingDBTxn{}
	svc := &RecurringTransactionService{repo: repo, dbTxn: db,
		transactions: closedBookings{accountClosed(model.Account{Name: "Retired wallet"})}}

	res, err := svc.RunDue(f.ctx)

	require.NoError(t, err)
	assert.Zero(t, res.Created)
	assert.Equal(t, []uuid.UUID{repo.rule.ID}, repo.paused)
	assert.Equal(t, onceRolledBack, db.counts(), "the occurrence isn't marked as run")
	require.Len(t, res.Failures, 1)
	assert.Contains(t, res.Failures[0].Reason, "Retired wallet is closed, so this was paused")

	// A rule for it can't be started, but can be saved paused.
	_, err = svc.Create(f.ctx, repo.rule)
	require.ErrorIs(t, err, ErrAccountClosed)
	repo.rule.Paused = true
	_, err = svc.Create(f.ctx, repo.rule)
	require.NoError(t, err)
	assert.Len(t, repo.saved, 1)
}
