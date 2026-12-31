package postgres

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

func TestEmailedReceipts(t *testing.T) {
	pool, txns, s := setup(t)
	repo, docs, reads := NewEmailedReceiptRepository(pool), NewTransactionDocumentRepository(pool), NewReceiptReadRepository(pool)
	owner := newLoginUser(t, pool, "Owner", uuid.NewString()+"@example.org")
	ctx := utils.WithReadableMailboxes(utils.WithUserID(context.Background(), owner), []string{"asha@example.com"})
	day := func(back int) string { return time.Now().AddDate(0, 0, -back).Format(time.DateOnly) }
	r := model.EmailedReceipt{
		ID: uuid.New(), Mailbox: "asha@example.com", Owner: owner, Party: "Freshbasket", Amount: 342.5, BoughtOn: day(1), SourceKey: "email:gmail:1",
		SizeBytes: 5, StoragePath: uuid.NewString(), Receipt: model.Receipt{Shop: "Freshbasket", Items: []model.ReceiptItem{{Name: "MILK", Amount: 342.5}}},
	}
	added, err := repo.Add(ctx, s.budgetID, r)
	require.NoError(t, err)
	require.True(t, added)
	again := r
	again.ID = uuid.New()
	added, err = repo.Add(ctx, s.budgetID, again)
	require.NoError(t, err)
	require.False(t, added, "one receipt a message")
	budgets, err := repo.Budgets(ctx)
	require.NoError(t, err)
	require.Contains(t, budgets, s.budgetID)

	pay := func(back int, amount float64) uuid.UUID { return mustCreate(t, txns, newTxn(s, day(back), amount)).ID }
	near, far := pay(2, -342.5), pay(25, -342.5)
	almost := pay(1, -343)
	pay(40, -342.5)
	pay(1, 342.5)
	mustExec(t, pool, `UPDATE payees SET name='Fresh Basket Pvt Ltd' WHERE id=(SELECT payee_id FROM transactions WHERE id=$1)`, far)
	found, err := repo.Payments(ctx, s.budgetID, r)
	require.NoError(t, err)
	ids := []uuid.UUID{}
	for _, p := range found {
		ids = append(ids, p.ID)
	}
	require.Equal(t, []uuid.UUID{near, far, almost}, ids, "the exact amount first, then the nearest day")

	require.NoError(t, repo.Attach(ctx, s.budgetID, r, near, "Freshbasket.txt"))
	_, err = repo.Lock(ctx, s.budgetID, r.ID)
	require.ErrorIs(t, err, repository.ErrNotFound)
	waiting, err := repo.Waiting(ctx, s.budgetID)
	require.NoError(t, err)
	require.Empty(t, waiting)
	settled, err := repo.Find(ctx, s.budgetID, r.SourceKey)
	require.NoError(t, err)
	require.True(t, settled.Settled)
	found, err = repo.Payments(ctx, s.budgetID, r)
	require.NoError(t, err)
	require.Len(t, found, 2, "a payment has one emailed receipt")

	// Only someone who may read the mailbox sees the document or what it says.
	reading := uuid.New()
	require.NoError(t, reads.Start(ctx, s.budgetID, model.ReceiptRead{TransactionID: near, DocumentIDs: []uuid.UUID{r.ID}, RequestedBy: owner}, reading))
	require.NoError(t, reads.Finish(ctx, s.budgetID, near, reading, &r.Receipt, ""))
	for reader, want := range map[context.Context]int{ctx: 1, context.Background(): 0} {
		list, err := docs.GetByTransactionId(reader, s.budgetID, near)
		require.NoError(t, err)
		require.Len(t, list, want)
		seen, err := reads.Library(reader, s.budgetID, []uuid.UUID{near})
		require.NoError(t, err)
		require.Len(t, seen, want)
		if want == 1 {
			require.True(t, list[0].EmailedReceipt && list[0].FromBill)
		}
	}

	r.ID, r.SourceKey = uuid.New(), "email:gmail:2"
	_, err = repo.Add(ctx, s.budgetID, r)
	require.NoError(t, err)
	require.NoError(t, repo.Dismiss(ctx, s.budgetID, r.ID))
	require.ErrorIs(t, repo.Dismiss(ctx, s.budgetID, r.ID), repository.ErrNotFound)
}
