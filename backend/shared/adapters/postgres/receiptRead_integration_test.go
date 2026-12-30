package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestReceiptRead(t *testing.T) {
	pool, txns, s := setup(t)
	ctx := context.Background()
	reads, docs := NewReceiptReadRepository(pool), NewTransactionDocumentRepository(pool)
	txn := mustCreate(t, txns, newTxn(s, "2026-12-14", -950))
	doc, err := docs.Create(ctx, model.TransactionDocument{
		BudgetID: s.budgetID, TransactionID: txn.ID, FileName: "r.jpg", MimeType: "image/jpeg", SizeBytes: 1, StoragePath: "r",
	})
	require.NoError(t, err)

	got, err := reads.Get(ctx, s.budgetID, txn.ID)
	require.NoError(t, err)
	require.Nil(t, got)

	first, second := uuid.New(), uuid.New()
	asked := model.ReceiptRead{TransactionID: txn.ID, DocumentIDs: []uuid.UUID{doc.ID}, RequestedBy: newLoginUser(t, pool, "Asker", uuid.NewString()+"@example.org")}
	require.NoError(t, reads.Start(ctx, s.budgetID, asked, first))
	require.NoError(t, reads.Finish(ctx, s.budgetID, txn.ID, first, nil, "couldn't read it"))
	got, err = reads.Get(ctx, s.budgetID, txn.ID)
	require.NoError(t, err)
	require.Equal(t, "couldn't read it", got.Error)

	// Asked again: the older job's late answer is dropped, the newer one's kept.
	require.NoError(t, reads.Start(ctx, s.budgetID, asked, second))
	require.NoError(t, reads.Finish(ctx, s.budgetID, txn.ID, first, &model.Receipt{Total: 1}, ""))
	got, err = reads.Get(ctx, s.budgetID, txn.ID)
	require.NoError(t, err)
	require.Nil(t, got.Receipt)
	require.Empty(t, got.Error)
	receipt := &model.Receipt{Shop: "Shop", Total: 950, Items: []model.ReceiptItem{{Name: "milk", Amount: 950, CategoryID: &s.categoryID}}}
	require.NoError(t, reads.Finish(ctx, s.budgetID, txn.ID, second, receipt, ""))
	got, err = reads.Get(ctx, s.budgetID, txn.ID)
	require.NoError(t, err)
	require.Equal(t, receipt, got.Receipt)
	require.Equal(t, asked.DocumentIDs, got.DocumentIDs)
	require.Equal(t, asked.RequestedBy, got.RequestedBy)
	require.Equal(t, second, *got.JobID)
	require.False(t, got.Pending(), "no such job")

	// A person files an item elsewhere, by its line and name.
	require.NoError(t, reads.Place(ctx, s.budgetID, txn.ID, 1, "milk", s.categoryID, asked.RequestedBy))
	got, err = reads.Get(ctx, s.budgetID, txn.ID)
	require.NoError(t, err)
	receipt.Items[0].ChosenBy = &asked.RequestedBy
	require.Equal(t, receipt, got.Receipt)
	for line, name := range map[int]string{0: "milk", 1: "bread", 2: "milk", -1: "milk"} {
		require.ErrorIs(t, reads.Place(ctx, s.budgetID, txn.ID, line, name, s.categoryID, asked.RequestedBy), repository.ErrNotFound, "%d %s", line, name)
	}
	require.ErrorIs(t, reads.Place(ctx, uuid.New(), txn.ID, 1, "milk", s.categoryID, asked.RequestedBy), repository.ErrNotFound)

	// The replaced job no longer has an asker, nor does another budget's.
	users, err := reads.AskedBy(ctx, s.budgetID, []uuid.UUID{first, second})
	require.NoError(t, err)
	require.Equal(t, map[uuid.UUID]uuid.UUID{second: asked.RequestedBy}, users)
	users, err = reads.AskedBy(ctx, uuid.New(), []uuid.UUID{second})
	require.NoError(t, err)
	require.Empty(t, users)

	// Another budget can't see it, and deleting the file deletes what was read off it.
	other, err := reads.Get(ctx, uuid.New(), txn.ID)
	require.NoError(t, err)
	require.Nil(t, other)
	require.NoError(t, docs.DeleteById(ctx, s.budgetID, doc.ID))
	got, err = reads.Get(ctx, s.budgetID, txn.ID)
	require.NoError(t, err)
	require.Nil(t, got)
	require.Error(t, docs.DeleteById(ctx, s.budgetID, doc.ID))
}
