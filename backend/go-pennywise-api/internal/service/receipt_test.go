package service

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type receiptStore struct {
	repository.TransactionDocumentRepository
	repository.ReceiptReadRepository
	job.Broker
	documents []model.TransactionDocument
	read      *model.ReceiptRead
	payloads  []string
}

func (s *receiptStore) GetByTransactionId(context.Context, uuid.UUID, uuid.UUID) ([]model.TransactionDocument, error) {
	return s.documents, nil
}
func (s *receiptStore) Get(context.Context, uuid.UUID, uuid.UUID) (*model.ReceiptRead, error) {
	return s.read, nil
}
func (s *receiptStore) Start(_ context.Context, _ uuid.UUID, read model.ReceiptRead, _ uuid.UUID) error {
	read.RequestedAt = time.Now()
	s.read = &read
	return nil
}
func (s *receiptStore) Enqueue(_ context.Context, _ string, payload []byte, _ ...job.EnqueueOption) (job.EnqueueResult, error) {
	s.payloads = append(s.payloads, string(payload))
	return job.EnqueueResult{JobID: uuid.New()}, nil
}

type receiptTxn struct {
	repository.TransactionRepository
	txn model.Transaction
}

func (s *receiptTxn) GetById(context.Context, uuid.UUID, uuid.UUID) (*model.Transaction, error) {
	return &s.txn, nil
}

func TestReceipts(t *testing.T) {
	user, id := uuid.New(), uuid.New()
	ctx := utils.WithUserID(utils.WithBudgetID(context.Background(), uuid.New()), user)
	store, txn := &receiptStore{}, &receiptTxn{txn: model.Transaction{ID: id, Amount: -100}}
	s := Receipts{Documents: store, Transactions: txn, Reads: store, Broker: store, DBTxn: fakeDBTxn{}}
	status := func() model.ReceiptStatus {
		t.Helper()
		view, err := s.View(ctx, id)
		require.NoError(t, err)
		return view.Status
	}

	require.Equal(t, model.ReceiptNotRead, status())
	_, err := s.Read(ctx, id)
	require.ErrorContains(t, err, "Attach a receipt first")

	store.documents = []model.TransactionDocument{{ID: uuid.New()}, {ID: uuid.New()}}
	for range 2 { // asking twice reads once
		view, err := s.Read(ctx, id)
		require.NoError(t, err)
		require.Equal(t, model.ReceiptReading, view.Status)
	}
	require.Len(t, store.payloads, 1)
	for _, want := range []uuid.UUID{id, store.documents[0].ID, store.documents[1].ID} {
		require.True(t, strings.Contains(store.payloads[0], want.String()))
	}

	require.Equal(t, user, store.read.RequestedBy)

	food := uuid.New()
	store.read.Receipt = &model.Receipt{Currency: "INR", Total: 100, Items: []model.ReceiptItem{{Name: "milk", Amount: 100, CategoryID: &food}}}
	view, err := s.View(ctx, id)
	require.NoError(t, err)
	require.Equal(t, 100.0, view.Suggestion.Parts[0].Amount)
	// The payment's amount as it is now, not when it was read.
	txn.txn.Amount = -250
	view, err = s.View(ctx, id)
	require.NoError(t, err)
	require.Contains(t, view.Suggestion.Problem, "this payment is ₹250")

	// Someone who can't open one of the files isn't told what was in it.
	all := store.documents
	store.documents = all[:1]
	require.Equal(t, model.ReceiptNotRead, status())
	store.documents = all

	store.read.Receipt = nil
	store.read.RequestedAt = time.Now().Add(-time.Hour)
	require.Equal(t, model.ReceiptFailed, status())
	_, err = s.Read(ctx, id) // a lost reading can be asked for again
	require.NoError(t, err)
	require.Len(t, store.payloads, 2)

	txn.txn.Amount = 100
	_, err = s.Read(ctx, id)
	require.ErrorContains(t, err, "Only a payment")
}

type receiptFiles struct {
	DocumentService
	readers []uuid.UUID
}

func (f *receiptFiles) Content(ctx context.Context, id uuid.UUID) (*model.TransactionDocument, io.ReadSeekCloser, error) {
	f.readers = utils.OriginalReaders(ctx)
	return &model.TransactionDocument{ID: id}, nil, nil
}

type noSharing struct {
	repository.DocumentSharing
	repository.MailConnectionRepository
}

func (noSharing) Shared(context.Context, uuid.UUID) (uuid.UUID, map[uuid.UUID]map[string]bool, error) {
	return uuid.Nil, nil, nil
}
func (noSharing) MailOwners(context.Context, uuid.UUID) (map[string]uuid.UUID, error) {
	return nil, nil
}

func TestReceiptFilesAreOnlyForAReadingUnderWay(t *testing.T) {
	id, listed, asker := uuid.New(), uuid.New(), uuid.New()
	person := utils.WithBudgetID(context.Background(), uuid.New())
	service := utils.WithRequestMetadata(person, func() utils.RequestMetadata {
		m := utils.RequestMetadataFromContext(person)
		m.VerifiedInternal = true
		return m
	}())
	files := &receiptFiles{}
	store := &receiptStore{read: &model.ReceiptRead{DocumentIDs: []uuid.UUID{listed}, RequestedBy: asker}}
	s := Receipts{Reads: store, Files: files, Access: &DocumentAccessPolicy{repo: noSharing{}}}

	_, _, err := s.File(service, id, listed)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{asker}, files.readers, "opened with the asker's access")

	_, _, err = s.File(person, id, listed)
	require.Error(t, err, "a person asks for the document itself")
	_, _, err = s.File(service, id, uuid.New())
	require.Error(t, err, "a document nobody asked to have read")
	store.read.Receipt = &model.Receipt{}
	_, _, err = s.File(service, id, listed)
	require.Error(t, err, "already read")
	store.read = nil
	_, _, err = s.File(service, id, listed)
	require.Error(t, err, "never asked for")
}
