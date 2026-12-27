package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestLikelyPurchase(t *testing.T) {
	paid := func(amounts ...float64) (n model.RefundNotice) {
		n.Amount = 500
		for _, a := range amounts {
			n.Purchases = append(n.Purchases, model.ExpectedTransaction{ID: uuid.New(), Amount: -a})
		}
		return n
	}
	require.Nil(t, likelyPurchase(paid()))
	n := paid(560)
	require.Equal(t, n.Purchases[0].ID, *likelyPurchase(n), "the only one")
	n = paid(500, 560)
	require.Equal(t, n.Purchases[0].ID, *likelyPurchase(n), "the only one of that price")
	require.Nil(t, likelyPurchase(paid(500, 500)))
	require.Nil(t, likelyPurchase(paid(520, 560)), "the user says which")
}

type fakeNotices struct {
	repository.ExpectedPaymentRepository
	saved []model.RefundRead
}

func (f *fakeNotices) SaveRefundNotice(_ context.Context, _ uuid.UUID, r model.RefundRead) error {
	f.saved = append(f.saved, r)
	return nil
}

type sameTx struct{}

func (sameTx) Do(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

func TestSaveNotice(t *testing.T) {
	repo := &fakeNotices{}
	s := ExpectedPayments{Repo: repo, Tx: sameTx{}}
	for _, r := range []model.RefundRead{
		{Amount: 10, SourceKey: "a"}, {Party: "Shop", SourceKey: "a"}, {Party: "Shop", Amount: -1, SourceKey: "a"}, {Party: "Shop", Amount: 10},
	} {
		require.NoError(t, s.SaveNotice(t.Context(), uuid.New(), r))
	}
	require.Empty(t, repo.saved)
	require.NoError(t, s.SaveNotice(t.Context(), uuid.New(), model.RefundRead{Party: " Shop ", Amount: 10, DueDate: "soon", SourceKey: "a"}))
	require.Equal(t, []model.RefundRead{{Party: "Shop", Amount: 10, SourceKey: "a", ReceivedOn: dayFrom(0)}}, repo.saved)
}

func TestARefundNoticeIsAReminder(t *testing.T) {
	n := model.RefundNotice{ID: uuid.New(), Party: "Railbook", Amount: 1840.5}
	got := currentAlerts(alertInput{Refunds: []model.RefundNotice{n}}, "2026-12-27")
	require.Equal(t, []model.Alert{{Kind: "owed", Key: "refund:" + n.ID.String(), Title: "Railbook says ₹1,840.50 is coming back",
		Body: "Expect it, and you'll be told when it arrives or if it's late."}}, got)
}
