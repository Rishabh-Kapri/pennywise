package service

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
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

func (s *receiptStore) Place(_ context.Context, _, _ uuid.UUID, line int, name string, category, by uuid.UUID) error {
	if line < 1 || line > len(s.read.Receipt.Items) || s.read.Receipt.Items[line-1].Name != name {
		return repository.ErrNotFound
	}
	it := &s.read.Receipt.Items[line-1]
	it.CategoryID, it.ChosenBy, it.Ask = &category, &by, false
	return nil
}

type receiptCategories struct {
	repository.CategoryRepository
	ids []uuid.UUID
}

func (c receiptCategories) GetAllSimplified(context.Context, uuid.UUID) ([]model.CategorySimplified, error) {
	out := []model.CategorySimplified{}
	for _, id := range c.ids {
		out = append(out, model.CategorySimplified{ID: id, Name: "c"})
	}
	return out, nil
}

func TestPlacingAnItem(t *testing.T) {
	user, id, food, home := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	ctx := utils.WithUserID(utils.WithBudgetID(context.Background(), uuid.New()), user)
	doc := uuid.New()
	store := &receiptStore{documents: []model.TransactionDocument{{ID: doc}}, read: &model.ReceiptRead{DocumentIDs: []uuid.UUID{doc}, Receipt: &model.Receipt{
		Currency: "INR", Total: 100, Items: []model.ReceiptItem{{Name: "BAG", Amount: 0}, {Name: "MILK", Amount: 60, CategoryID: &food}, {Name: "LAMP", Amount: 40, Ask: true}},
	}}}
	s := Receipts{
		Documents: store, Transactions: &receiptTxn{txn: model.Transaction{ID: id, Amount: -100}}, Reads: store,
		Categories: receiptCategories{ids: []uuid.UUID{food, home}}, Memory: ReceiptMemory{Reads: store, Broker: store},
	}
	view, err := s.View(ctx, id)
	require.NoError(t, err)
	require.Nil(t, view.Suggestion.Parts[1].CategoryID)
	lamp := view.Suggestion.Parts[1].Items[0]
	require.Equal(t, 3, lamp.Line, "its place on the receipt, free lines included")
	require.True(t, lamp.Ask)

	view, err = s.Place(ctx, id, lamp.Line, lamp.Name, home)
	require.NoError(t, err)
	require.Equal(t, home, *view.Suggestion.Parts[1].CategoryID)
	require.Equal(t, user, *store.read.Receipt.Items[2].ChosenBy)
	require.Len(t, store.payloads, 1, "memory hears of it")
	require.NotContains(t, store.payloads[0], "LAMP", "jobs are kept")

	for name, place := range map[string]func() error{
		"another item's name": func() error { _, err := s.Place(ctx, id, 2, "LAMP", home); return err },
		"no such line":        func() error { _, err := s.Place(ctx, id, 9, "LAMP", home); return err },
		"not a category":      func() error { _, err := s.Place(ctx, id, 3, "LAMP", uuid.New()); return err },
		"can't open the file": func() error {
			store.documents = nil
			_, err := s.Place(ctx, id, 3, "LAMP", home)
			return err
		},
	} {
		require.Error(t, place(), name)
	}
	require.Len(t, store.payloads, 1)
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
	_, err := s.Read(ctx, id, nil)
	require.ErrorContains(t, err, "Attach a receipt first")

	bill := model.TransactionDocument{ID: uuid.New(), FromBill: true}
	store.documents = []model.TransactionDocument{bill}
	_, err = s.Read(ctx, id, nil)
	require.ErrorContains(t, err, "Attach a receipt first", "a bill's PDF never goes to the receipt model")

	store.documents = []model.TransactionDocument{{ID: uuid.New()}, {ID: uuid.New()}, bill}
	for range 2 { // asking twice reads once
		view, err := s.Read(ctx, id, nil)
		require.NoError(t, err)
		require.Equal(t, model.ReceiptReading, view.Status)
	}
	require.Len(t, store.payloads, 1)
	require.NotContains(t, store.payloads[0], bill.ID.String())
	store.documents = store.documents[:2]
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
	_, err = s.Read(ctx, id, nil) // a lost reading can be asked for again
	require.NoError(t, err)
	require.Len(t, store.payloads, 2)

	txn.txn.Amount = 100
	_, err = s.Read(ctx, id, nil)
	require.ErrorContains(t, err, "Only a payment")
}

type fakeReceiptFiles struct {
	readers []uuid.UUID
}

func (f *fakeReceiptFiles) Content(ctx context.Context, id uuid.UUID) (*model.TransactionDocument, io.ReadSeekCloser, error) {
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
	files := &fakeReceiptFiles{}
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
