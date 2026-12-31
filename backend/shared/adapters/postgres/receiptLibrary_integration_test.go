package postgres

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

func TestReceiptLibrary(t *testing.T) {
	pool, txns, s := setup(t)
	reads, docs := NewReceiptReadRepository(pool), NewTransactionDocumentRepository(pool)
	owner := newLoginUser(t, pool, "Owner", uuid.NewString()+"@example.org")
	mine := utils.WithOriginalReaders(utils.WithUserID(context.Background(), owner), []uuid.UUID{owner})
	other := context.Background() // can open pictures, not the owner's PDFs
	attach := func(txn uuid.UUID, mime string) uuid.UUID {
		t.Helper()
		doc, err := docs.Create(mine, model.TransactionDocument{
			BudgetID: s.budgetID, TransactionID: txn, FileName: "r", MimeType: mime, SizeBytes: 1, StoragePath: uuid.NewString(),
		})
		require.NoError(t, err)
		return doc.ID
	}
	search := func(ctx context.Context, text string) []model.DocumentListItem {
		t.Helper()
		page, err := docs.Search(ctx, s.budgetID, model.DocumentFilter{Search: text})
		require.NoError(t, err)
		require.Len(t, page.Data, page.Total)
		return page.Data
	}

	photo := mustCreate(t, txns, newTxn(s, "2026-12-14", -950))
	mixed := mustCreate(t, txns, newTxn(s, "2026-12-15", -400))
	heic := mustCreate(t, txns, newTxn(s, "2026-12-16", -10))
	income := mustCreate(t, txns, newTxn(s, "2026-12-17", 900))
	photoDoc := attach(photo.ID, "image/jpeg")
	mixedDocs := []uuid.UUID{attach(mixed.ID, "image/png"), attach(mixed.ID, "application/pdf")}
	attach(heic.ID, "image/heic")
	attach(income.ID, "image/jpeg")

	unread, err := reads.Unread(mine, s.budgetID)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{mixed.ID, photo.ID}, unread, "newest first, only what can be read")
	unread, err = reads.Unread(mine, uuid.New())
	require.NoError(t, err)
	require.Empty(t, unread)
	readable := map[uuid.UUID]bool{}
	for _, d := range search(mine, "") {
		readable[d.TransactionID] = d.Readable
	}
	require.Equal(t, map[uuid.UUID]bool{photo.ID: true, mixed.ID: true, heic.ID: false, income.ID: false}, readable)

	save := func(txn uuid.UUID, ids []uuid.UUID, r *model.Receipt) {
		t.Helper()
		id := uuid.New()
		require.NoError(t, reads.Start(mine, s.budgetID, model.ReceiptRead{TransactionID: txn, DocumentIDs: ids, RequestedBy: owner}, id))
		require.NoError(t, reads.Finish(mine, s.budgetID, txn, id, r, ""))
	}
	save(photo.ID, []uuid.UUID{photoDoc}, &model.Receipt{Shop: "Freshbasket", Items: []model.ReceiptItem{{Name: "AMUL TAAZA 500ML", What: "milk"}}})
	save(mixed.ID, mixedDocs, &model.Receipt{Shop: "Lampworks", Items: []model.ReceiptItem{{Name: "LED WARM", What: "lamp"}}})

	for text, want := range map[string]uuid.UUID{"taaza": photo.ID, "MILK": photo.ID, "freshbask": photo.ID, "lamp": mixed.ID} {
		found := search(mine, text)
		require.NotEmpty(t, found, text)
		for _, d := range found {
			require.Equal(t, want, d.TransactionID, text)
		}
	}
	require.Empty(t, search(mine, "treadmill"))
	page, err := docs.Search(mine, s.budgetID, model.DocumentFilter{TransactionIDs: []uuid.UUID{mixed.ID}})
	require.NoError(t, err)
	require.Equal(t, 2, page.Total)

	// Someone who can't open every page is told nothing of what was read.
	require.Empty(t, search(other, "lamp"))
	require.Len(t, search(other, "milk"), 1)
	both := []uuid.UUID{photo.ID, mixed.ID}
	got, err := reads.Library(mine, s.budgetID, both)
	require.NoError(t, err)
	require.Len(t, got, 2)
	got, err = reads.Library(other, s.budgetID, both)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, photo.ID, got[0].TransactionID)
	got, err = reads.Library(mine, uuid.New(), both)
	require.NoError(t, err)
	require.Empty(t, got)

	// How a payment is filed now, for the person who had its receipt read.
	records, err := reads.Purchases(other, s.budgetID, owner, both)
	require.NoError(t, err)
	require.Len(t, records, 2)
	for _, r := range records {
		require.Len(t, r.Categories, 1)
		require.NotEmpty(t, r.Payee)
	}
	home := uuid.New()
	_, err = pool.Exec(mine, `INSERT INTO categories (id,budget_id,category_group_id,name) SELECT $1,budget_id,category_group_id,'Home' FROM categories WHERE id=$2`, home, s.categoryID)
	require.NoError(t, err)
	_, err = pool.Exec(mine, `UPDATE transactions SET category_parts=jsonb_build_array(
 jsonb_build_object('categoryId',category_id,'amount',-900),jsonb_build_object('categoryId',$2::uuid,'amount',-50)) WHERE id=$1`, photo.ID, home)
	require.NoError(t, err)
	save(photo.ID, []uuid.UUID{photoDoc}, &model.Receipt{Items: []model.ReceiptItem{
		{Name: "FREE BAG"}, {Name: "LED 9W", What: "bulb", Amount: 50, CategoryID: &home}, {Name: "MILK", Amount: 900},
	}})
	records, err = reads.Purchases(other, s.budgetID, owner, []uuid.UUID{photo.ID})
	require.NoError(t, err)
	require.Len(t, records[0].Categories, 2)
	require.Contains(t, records[0].Categories, "Home")
	require.Equal(t, []model.ReadItem{{Name: "LED 9W", What: "bulb", Category: "Home"}, {Name: "MILK"}}, records[0].Items)
	records, err = reads.Purchases(mine, s.budgetID, uuid.New(), both)
	require.NoError(t, err)
	require.Empty(t, records, "someone else's")

	// A reading with no items yet doesn't break the search.
	running := uuid.New()
	require.NoError(t, reads.Start(mine, s.budgetID, model.ReceiptRead{TransactionID: photo.ID, DocumentIDs: []uuid.UUID{photoDoc}, RequestedBy: owner}, running))
	require.Empty(t, search(mine, "milk"))
	require.NoError(t, reads.Drop(mine, s.budgetID, photo.ID, uuid.New()))
	left, err := reads.Get(mine, s.budgetID, photo.ID)
	require.NoError(t, err)
	require.NotNil(t, left, "another job's")
	require.NoError(t, reads.Drop(mine, s.budgetID, photo.ID, running))
	left, err = reads.Get(mine, s.budgetID, photo.ID)
	require.NoError(t, err)
	require.Nil(t, left)

	on, hasModel, err := reads.Automatic(mine, s.budgetID)
	require.NoError(t, err)
	require.True(t, on, "on until switched off")
	require.False(t, hasModel)
	require.NoError(t, reads.SetAutomatic(mine, s.budgetID, false))
	on, _, err = reads.Automatic(mine, s.budgetID)
	require.NoError(t, err)
	require.False(t, on)
}

func TestReceiptCalls(t *testing.T) {
	pool, _, s := setup(t)
	reads, usage, ctx := NewReceiptReadRepository(pool), NewLLMUsageRepository(pool), context.Background()
	owner := newLoginUser(t, pool, "Owner", uuid.NewString()+"@example.org")
	_, err := pool.Exec(ctx, `UPDATE budgets SET user_id=$2 WHERE id=$1`, s.budgetID, owner)
	require.NoError(t, err)
	read := func() (uuid.UUID, uuid.UUID) {
		t.Helper()
		queued, err := NewPgJobBrokerAdapter(pool).Enqueue(ctx, model.JobTypeReceiptRead, []byte(`{}`), job.WithQueue("q"), job.WithBudgetID(&s.budgetID))
		require.NoError(t, err)
		run, err := NewAgentRepository(pool).StartJobRun(ctx, repository.StartJobRunParams{
			JobID: queued.JobID, BudgetID: s.budgetID, AgentKey: model.AgentKeyPipeline,
		})
		require.NoError(t, err)
		return queued.JobID, run.ID
	}
	mine, run := read()
	_, otherRun := read()
	for _, u := range []model.LLMUsage{
		{AgentRunID: &run, Purpose: model.LLMPurposeReceiptRead, Provider: "ollama", Model: "gemma", LatencyMs: 2000, Status: model.LLMUsageStatusError, Error: new("off")},
		{AgentRunID: &run, Purpose: model.LLMPurposeReceiptRead, Provider: "openrouter", Model: "haiku", InputTokens: new(1764), OutputTokens: new(57)},
		{AgentRunID: &otherRun, Purpose: model.LLMPurposeReceiptRead, Provider: "ollama", Model: "other"},
	} {
		u.BudgetID = &s.budgetID
		require.NoError(t, usage.Record(ctx, u))
	}
	calls, err := reads.Calls(ctx, s.budgetID, []uuid.UUID{mine})
	require.NoError(t, err)
	require.Len(t, calls, 2)
	require.Equal(t, "off", calls[0].Error)
	require.False(t, calls[0].Cloud)
	require.True(t, calls[1].Cloud)
	require.Equal(t, 1764, *calls[1].InputTokens)
	calls, err = reads.Calls(ctx, uuid.New(), []uuid.UUID{mine})
	require.NoError(t, err)
	require.Empty(t, calls, "another budget's")
}
