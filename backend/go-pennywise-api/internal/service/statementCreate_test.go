package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// testStatementLedger is every repository CreateMissing needs, over one list of
// transactions.
type testStatementLedger struct {
	repository.TransactionRepository
	txns    []model.Transaction
	onLock  func(*testStatementLedger) // what arrives just before a row is checked
	account uuid.UUID
}

func (l *testStatementLedger) add(amount float64) uuid.UUID {
	id := uuid.New()
	l.txns = append(l.txns, model.Transaction{ID: id, AccountID: &l.account, Amount: amount, Date: "2026-12-03", CreatedAt: time.Now()})
	return id
}

func (l *testStatementLedger) GetAll(context.Context, uuid.UUID, *model.TransactionFilter) ([]model.Transaction, error) {
	return l.txns, nil
}

func (l *testStatementLedger) LockForDedupe(context.Context, uuid.UUID, uuid.UUID, float64) error {
	if l.onLock != nil {
		l.onLock(l)
	}
	return nil
}

type statementCreates struct {
	ledger *testStatementLedger
}

func (c statementCreates) CreateInTx(_ context.Context, txn model.Transaction) ([]model.Transaction, error) {
	txn.ID = c.ledger.add(txn.Amount)
	return []model.Transaction{txn}, nil
}

type oneImport struct {
	repository.StatementImportRepository
	imp model.StatementImport
}

func (r oneImport) GetByID(context.Context, uuid.UUID, uuid.UUID) (*model.StatementImport, error) {
	imp := r.imp
	return &imp, nil
}

type noAccounts struct{ repository.AccountRepository }

func (noAccounts) GetAll(context.Context, uuid.UUID) ([]model.Account, error) { return nil, nil }

type noPayees struct{ repository.PayeesRepository }

func (noPayees) GetAll(context.Context, uuid.UUID) ([]model.Payee, error) { return nil, nil }

type noCategories struct{ repository.CategoryRepository }

func (noCategories) GetAll(context.Context, uuid.UUID) ([]model.Category, error) { return nil, nil }

func TestCreateMissingEqualRows(t *testing.T) {
	account, payee := uuid.New(), uuid.New()
	rows := []model.StatementRow{
		{ID: "0-0", Date: "2026-12-03", Description: "METRO FARE", Amount: 20, Direction: model.StatementDebit},
		{ID: "0-1", Date: "2026-12-04", Description: "METRO FARE", Amount: 20, Direction: model.StatementDebit},
	}
	create := func(ledger *testStatementLedger) *model.StatementCreateResult {
		t.Helper()
		ledger.account = account
		s := NewStatements(StatementDeps{
			Imports: oneImport{imp: model.StatementImport{
				Status:   model.StatementImportReady,
				Sections: []model.StatementSection{{Kind: model.StatementKindBank, AccountID: &account, Rows: rows}},
			}},
			Transactions: ledger, Booker: statementCreates{ledger: ledger},
			Accounts: noAccounts{}, Payees: noPayees{}, Categories: noCategories{}, Tx: fakeDBTxn{},
		}).Booking
		res, err := s.CreateMissing(utils.WithBudgetID(context.Background(), uuid.New()), uuid.New(), model.StatementCreateReq{
			Items: []model.StatementCreateItem{{RowID: "0-0", PayeeID: &payee}, {RowID: "0-1", PayeeID: &payee}},
		})
		require.NoError(t, err)
		require.Empty(t, res.Failed)
		return res
	}

	require.Len(t, create(&testStatementLedger{}).Created, 2)

	// The bank's alert for the first fare arrives after the page was read: that
	// row, and any other it could be, is left for a fresh look.
	arrived := false
	res := create(&testStatementLedger{onLock: func(l *testStatementLedger) {
		if !arrived {
			arrived = true
			l.add(-20)
		}
	}})
	require.Empty(t, res.Created)
	require.Equal(t, []string{"0-0", "0-1"}, res.Skipped)
}
