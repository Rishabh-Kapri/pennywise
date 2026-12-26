package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestReceiptUpload(t *testing.T) {
	pool, txns, s := setup(t)
	ctx := context.Background()
	repo, docs := NewReceiptUploadRepository(pool), NewTransactionDocumentRepository(pool)
	user, first := newLoginUser(t, pool, "Buyer", uuid.NewString()+"@example.org"), uuid.New()
	u, err := repo.Create(ctx, model.ReceiptUpload{
		ID: uuid.New(), BudgetID: s.budgetID, AccountID: s.accountID, UploadedBy: user, MimeType: "image/jpeg",
		SizeBytes: 3, StoragePath: "a/b.jpg", ContentHash: "h", JobID: &first,
	})
	require.NoError(t, err)
	open := func() int {
		t.Helper()
		list, err := repo.Open(ctx, s.budgetID, user)
		require.NoError(t, err)
		return len(list)
	}
	require.Equal(t, 1, open())
	_, err = repo.Get(ctx, uuid.New(), u.ID)
	require.ErrorIs(t, err, repository.ErrNotFound)

	// Only the newest job's answer is kept.
	second := uuid.New()
	require.NoError(t, repo.Start(ctx, s.budgetID, u.ID, second))
	kept, err := repo.Finish(ctx, s.budgetID, u.ID, first, nil, "late")
	require.NoError(t, err)
	require.False(t, kept)
	read := &model.Receipt{Shop: "Shop", Total: 950, Items: []model.ReceiptItem{{Name: "milk", Amount: 950, CategoryID: &s.categoryID}}}
	kept, err = repo.Finish(ctx, s.budgetID, u.ID, second, read, "")
	require.NoError(t, err)
	require.True(t, kept)

	// Payments near its amount and date, the exact one first.
	near := mustCreate(t, txns, newTxn(s, "2026-12-14", -949.5))
	exact := mustCreate(t, txns, newTxn(s, "2026-12-16", -950))
	mustCreate(t, txns, newTxn(s, "2026-12-14", 950))
	mustCreate(t, txns, newTxn(s, "2026-12-14", -952))
	mustCreate(t, txns, newTxn(s, "2026-12-18", -950))
	found, err := repo.Payments(ctx, s.budgetID, s.accountID, 950, "2026-12-15", 2)
	require.NoError(t, err)
	require.Len(t, found, 2)
	require.Equal(t, exact.ID, found[0].ID)
	require.Equal(t, near.ID, found[1].ID)
	require.Equal(t, 950.0, found[0].Amount)
	require.Equal(t, "2026-12-16", found[0].Date)
	require.False(t, found[0].HasDocuments)

	attach := func(txn uuid.UUID) uuid.UUID {
		t.Helper()
		doc, err := docs.Create(ctx, model.TransactionDocument{
			BudgetID: s.budgetID, TransactionID: txn, FileName: "r.jpg", MimeType: "image/jpeg", SizeBytes: 1, StoragePath: "a/b.jpg",
		})
		require.NoError(t, err)
		u.TransactionID, u.DocumentID, u.Matched = &txn, &doc.ID, true
		require.NoError(t, repo.Save(ctx, *u))
		return doc.ID
	}
	document := attach(exact.ID)
	outcome := func() model.ReceiptUploadOutcome {
		t.Helper()
		found, err := repo.Outcomes(ctx, s.budgetID, []uuid.UUID{u.ID, uuid.New()})
		require.NoError(t, err)
		require.Len(t, found, 1)
		return found[0]
	}
	one := 1
	require.Equal(t, model.ReceiptUploadOutcome{ID: u.ID, UploadedBy: user, Matched: true, Items: &one, TransactionID: &exact.ID}, outcome())
	payment, err := repo.Payment(ctx, s.budgetID, exact.ID)
	require.NoError(t, err)
	require.True(t, payment.HasDocuments)
	kept, err = repo.Finish(ctx, s.budgetID, u.ID, second, nil, "a person settled it")
	require.NoError(t, err)
	require.False(t, kept)
	same, err := repo.SameFile(ctx, s.budgetID, "h")
	require.NoError(t, err)
	require.Equal(t, read, same.Receipt)

	// Taken off the payment first, deleting the document leaves it.
	u.TransactionID, u.DocumentID, u.Matched = nil, nil, false
	require.NoError(t, repo.Save(ctx, *u))
	require.NoError(t, docs.DeleteById(ctx, s.budgetID, document))
	require.Equal(t, 1, open())

	// Once its transaction is deleted it is gone from the list and can be added again.
	attach(near.ID)
	_, err = pool.Exec(ctx, `UPDATE transactions SET deleted=true WHERE id=$1`, near.ID)
	require.NoError(t, err)
	require.Equal(t, 0, open())
	require.True(t, outcome().Deleted)
	_, err = txns.GetById(ctx, s.budgetID, near.ID)
	require.ErrorIs(t, err, repository.ErrNotFound)
	same, err = repo.SameFile(ctx, s.budgetID, "h")
	require.NoError(t, err)
	require.Nil(t, same)

	// Deleting its document deletes what was read off it.
	require.NoError(t, docs.DeleteById(ctx, s.budgetID, attach(exact.ID)))
	_, err = repo.Get(ctx, s.budgetID, u.ID)
	require.ErrorIs(t, err, repository.ErrNotFound)
}
