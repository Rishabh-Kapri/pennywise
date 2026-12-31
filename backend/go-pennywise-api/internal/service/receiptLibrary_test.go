package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// libraryStore adds the library's side to receiptStore.
type libraryStore struct {
	receiptStore
	on, hasModel bool
	unread       []uuid.UUID
	page         []model.DocumentListItem
	runAt        time.Time
	calls        []model.ReadingCall
}

func (s *libraryStore) Calls(context.Context, uuid.UUID, []uuid.UUID) ([]model.ReadingCall, error) {
	return s.calls, nil
}

func (s *libraryStore) Automatic(context.Context, uuid.UUID) (bool, bool, error) {
	return s.on, s.hasModel, nil
}
func (s *libraryStore) SetAutomatic(_ context.Context, _ uuid.UUID, on bool) error {
	s.on = on
	return nil
}
func (s *libraryStore) Unread(context.Context, uuid.UUID) ([]uuid.UUID, error) { return s.unread, nil }
func (s *libraryStore) Library(context.Context, uuid.UUID, []uuid.UUID) ([]model.ReceiptRead, error) {
	return []model.ReceiptRead{*s.read}, nil
}
func (s *libraryStore) Search(context.Context, uuid.UUID, model.DocumentFilter) (model.DocumentLibraryResponse, error) {
	return model.DocumentLibraryResponse{Data: s.page}, nil
}
func (s *libraryStore) Enqueue(ctx context.Context, kind string, payload []byte, opts ...job.EnqueueOption) (job.EnqueueResult, error) {
	o, err := job.ResolveEnqueueOptions(kind, payload, opts...)
	if err != nil {
		return job.EnqueueResult{}, err
	}
	s.runAt = o.RunAt
	return s.receiptStore.Enqueue(ctx, kind, payload)
}

func newLibrary(amount float64) (*libraryStore, ReceiptLibrary, uuid.UUID, context.Context) {
	id := uuid.New()
	store := &libraryStore{on: true, hasModel: true}
	store.documents = []model.TransactionDocument{{ID: uuid.New(), MimeType: "image/jpeg"}}
	return store, ReceiptLibrary{
		Receipts: Receipts{
			Documents: store, Transactions: &receiptTxn{txn: model.Transaction{ID: id, Amount: amount}},
			Reads: store, Broker: store, DBTxn: fakeDBTxn{},
		},
		Files: &DocumentService{repo: store},
	}, id, utils.WithUserID(utils.WithBudgetID(context.Background(), uuid.New()), uuid.New())
}

func TestAttachedReceiptIsRead(t *testing.T) {
	store, library, id, ctx := newLibrary(-100)
	library.Attached(ctx, id)
	require.Len(t, store.payloads, 1)
	require.Contains(t, store.payloads[0], `"trigger":"attached"`)
	require.Greater(t, time.Until(store.runAt), attachedWait/2, "the next photo gets a moment to arrive")

	// The next page joins, though the first is still waiting to be read.
	page := uuid.New()
	store.documents = append(store.documents, model.TransactionDocument{ID: page, MimeType: "image/jpeg"})
	library.Attached(ctx, id)
	require.Len(t, store.payloads, 2)
	require.Contains(t, store.read.DocumentIDs, page)

	for name, change := range map[string]func(*libraryStore){
		"switched off": func(s *libraryStore) { s.on = false },
		"no model":     func(s *libraryStore) { s.hasModel = false },
		"HEIC":         func(s *libraryStore) { s.documents[0].MimeType = "image/heic" },
		"a bill's PDF": func(s *libraryStore) { s.documents[0].FromBill = true },
		"an item was moved by hand": func(s *libraryStore) {
			by := uuid.New()
			s.read = &model.ReceiptRead{Receipt: &model.Receipt{Items: []model.ReceiptItem{{ChosenBy: &by}}}}
		},
	} {
		store, library, id, ctx := newLibrary(-100)
		change(store)
		library.Attached(ctx, id)
		require.Empty(t, store.payloads, name)
	}
	store, library, id, ctx = newLibrary(100)
	library.Attached(ctx, id)
	require.Empty(t, store.payloads, "money received has no receipt to split")
}

func TestReceiptLibrary(t *testing.T) {
	store, library, id, ctx := newLibrary(-250)
	food, doc := uuid.New(), store.documents[0].ID
	library.Receipts.Categories = receiptCategories{ids: []uuid.UUID{food}}
	tile := func(doc uuid.UUID, readable bool) model.DocumentListItem {
		return model.DocumentListItem{TransactionDocument: model.TransactionDocument{ID: doc, TransactionID: id}, TransactionAmount: -250, Readable: readable}
	}
	store.page = []model.DocumentListItem{tile(doc, true), tile(uuid.New(), true), tile(uuid.New(), false)}
	list := func() []model.DocumentListItem {
		t.Helper()
		page, err := library.List(ctx, model.DocumentFilter{})
		require.NoError(t, err)
		return page.Data
	}

	store.read = &model.ReceiptRead{TransactionID: id, DocumentIDs: []uuid.UUID{doc}, Receipt: &model.Receipt{
		Shop: "Freshbasket", Total: 100, Items: []model.ReceiptItem{{Name: "AMUL TAAZA", What: "milk", Amount: 100, CategoryID: &food}},
	}}
	got := list()
	require.Equal(t, model.ReceiptReady, got[0].Reading.Status)
	require.Equal(t, []model.ReadItem{{Name: "AMUL TAAZA", What: "milk", Amount: 100, Category: "c"}}, got[0].Reading.Items)
	require.Contains(t, got[0].Reading.Problem, "this payment is ₹250")
	require.Equal(t, model.ReceiptNotRead, got[1].Reading.Status, "attached after the reading")
	require.Nil(t, got[2].Reading)

	hourAgo := time.Now().Add(-time.Hour)
	for status, read := range map[model.ReceiptStatus]model.ReceiptRead{
		model.ReceiptQueued:  {JobStatus: "queued", RequestedAt: hourAgo},
		model.ReceiptReading: {JobStatus: "running", RequestedAt: hourAgo},
		model.ReceiptFailed:  {JobStatus: "dead", RequestedAt: hourAgo},
	} {
		read.TransactionID, read.DocumentIDs = id, []uuid.UUID{doc}
		store.read = &read
		require.Equal(t, status, list()[0].Reading.Status)
	}

	store.unread = []uuid.UUID{id, uuid.New()}
	view, err := library.CatchUp(ctx)
	require.NoError(t, err)
	require.Equal(t, 2, view.Unread)
	require.Len(t, store.payloads, 2)
	require.Contains(t, store.payloads[0], `"trigger":"catch_up"`)

	_, err = library.SetAutomatic(utils.WithBudgetRole(ctx, model.BudgetRoleEditor), false)
	require.ErrorIs(t, err, errOwnerOnly)
	view, err = library.SetAutomatic(utils.WithBudgetRole(ctx, model.BudgetRoleOwner), false)
	require.NoError(t, err)
	require.False(t, view.Enabled)
	require.True(t, view.CanEdit)
}

func TestReadingMarksADiscountAlreadyInThePrices(t *testing.T) {
	r := model.Receipt{Currency: "INR", Total: 750, Items: []model.ReceiptItem{{Name: "SHIRT", Amount: 750}},
		Extras: []model.ReceiptExtra{{Name: "You saved", Amount: -250}, {Name: "Bag", Amount: 0.25}}}
	got := documentReading(model.ReceiptRead{Receipt: &r}, 750, nil)
	require.Empty(t, got.Problem)
	require.True(t, got.Extras[0].Included)
	require.False(t, got.Extras[1].Included)
	require.False(t, r.Extras[0].Included, "the stored reading stays as it was read")
	require.False(t, documentReading(model.ReceiptRead{Receipt: &r}, 500, nil).Extras[0].Included)
}

type ownersModels []model.UserLLMModel

func (m ownersModels) ListUsableForBudget(context.Context, uuid.UUID, ...model.LLMModelKind) ([]model.UserLLMModel, error) {
	return m, nil
}

func TestReadWithAPickedModel(t *testing.T) {
	store, library, id, ctx := newLibrary(-100)
	cloud := model.UserLLMModel{ID: uuid.New(), Kind: model.LLMModelChat, Provider: model.LLMProviderOpenRouter, Slug: "haiku"}
	s := library.Receipts
	s.Models = ownersModels{cloud}
	owner := utils.WithBudgetRole(ctx, model.BudgetRoleOwner)
	pick := &model.ReceiptModel{ID: cloud.ID, IgnorePrivacy: true}

	_, err := s.Read(utils.WithBudgetRole(ctx, model.BudgetRoleEditor), id, pick)
	require.ErrorIs(t, err, errOwnerOnly)
	_, err = s.Read(owner, id, &model.ReceiptModel{ID: cloud.ID})
	require.ErrorContains(t, err, "privacy settings")
	require.Empty(t, store.payloads)

	_, err = s.Read(owner, id, pick)
	require.NoError(t, err)
	require.Contains(t, store.payloads[0], `"model":{"modelId":"`+cloud.ID.String()+`","ignorePrivacy":true}`)

	// One waiting for the owner's server is replaced; one being read isn't.
	store.read.JobStatus = "queued"
	_, err = s.Read(owner, id, pick)
	require.NoError(t, err)
	require.Len(t, store.payloads, 2)
	store.read.JobStatus = "running"
	_, err = s.Read(owner, id, pick)
	require.ErrorContains(t, err, "being read right now")

	// A bill's PDF has the owner's address on it, so no pick opens it.
	store.read, store.documents[0].FromBill = nil, true
	_, err = s.Read(owner, id, pick)
	require.ErrorContains(t, err, "Attach a receipt first")
	require.Len(t, store.payloads, 2)
}

func TestLibrarySaysHowAReceiptWasRead(t *testing.T) {
	store, library, id, ctx := newLibrary(-100)
	library.Receipts.Categories = receiptCategories{}
	doc, jobID := store.documents[0].ID, uuid.New()
	store.page = []model.DocumentListItem{{TransactionDocument: model.TransactionDocument{ID: doc, TransactionID: id}, Readable: true}}
	store.read = &model.ReceiptRead{TransactionID: id, DocumentIDs: []uuid.UUID{doc}, JobID: &jobID, Attempts: 2, PrivacyIgnored: true, Error: "no"}
	run := func(role model.BudgetRole) *model.ReadingRun {
		t.Helper()
		page, err := library.List(utils.WithBudgetRole(ctx, role), model.DocumentFilter{})
		require.NoError(t, err)
		return page.Data[0].Reading.Run
	}
	require.Nil(t, run(model.BudgetRoleOwner), "no model was asked yet")

	store.calls = []model.ReadingCall{{JobID: jobID, Model: "gemma", Error: "out of memory"}}
	got := run(model.BudgetRoleOwner)
	require.Equal(t, 2, got.Attempts)
	require.True(t, got.PrivacyIgnored)
	require.Equal(t, "out of memory", got.Calls[0].Error)
	require.Empty(t, run(model.BudgetRoleEditor).Calls[0].Error, "the provider's words are the owner's")
}
