package service

import (
	"context"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/client"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRupees(t *testing.T) {
	for amount, want := range map[float64]string{0: "₹0", 999: "₹999", 1200.5: "₹1,200.50", 120500: "₹1,20,500", 12345678: "₹1,23,45,678"} {
		assert.Equal(t, want, rupees(amount))
	}
}

func TestCurrentAlerts(t *testing.T) {
	const today = "2026-03-10"
	bank := uuid.New()
	bill := func(due string, amount float64, autopay bool) model.Bill {
		return model.Bill{ID: uuid.New(), Party: "Power", Account: "HDFC", AccountID: &bank, DueDate: due, Amount: amount, Autopay: autopay, Status: "upcoming"}
	}
	titles := func(in alertInput) []string {
		out := []string{}
		for _, a := range currentAlerts(in, today) {
			out = append(out, a.Title)
		}
		return out
	}
	rich := map[uuid.UUID]float64{bank: 5000}

	assert.Equal(t, []string{"Power is due in 3 days"}, titles(alertInput{Bills: []model.Bill{bill("2026-03-13", 1200, false)}}))
	assert.Empty(t, titles(alertInput{Bills: []model.Bill{bill("2026-03-14", 1200, false)}}), "too early")
	assert.Empty(t, titles(alertInput{Bills: []model.Bill{bill("2026-03-12", 1200, true)}, Balances: rich}), "autopay with enough money needs nothing")
	assert.Empty(t, titles(alertInput{Bills: []model.Bill{bill("2026-03-12", 1200, true)}}), "an unknown balance isn't a short one")
	assert.Equal(t, []string{"HDFC may run short"}, titles(alertInput{Balances: rich,
		Bills: []model.Bill{bill("2026-03-12", 3000, true), bill("2026-03-11", 3000, true)}}), "both debits together are too much")

	fresh := bill("2026-03-30", 1200, true)
	fresh.ArrivedOn = "2026-03-09"
	assert.Equal(t, []string{"Power bill: ₹1,200"}, titles(alertInput{Bills: []model.Bill{fresh}}))
	fresh.ArrivedOn = "2026-03-08"
	assert.Empty(t, titles(alertInput{Bills: []model.Bill{fresh}}), "no longer news")
	unread := model.Bill{ID: uuid.New(), Party: "Power", Status: "upcoming", Problem: "Couldn't read the amount."}
	assert.Equal(t, []string{"Power bill needs you"}, titles(alertInput{Bills: []model.Bill{unread}}))

	past := bill("2026-03-08", 1200, true)
	past.Status = "unconfirmed"
	assert.Equal(t, []string{"Power debit not seen"}, titles(alertInput{Bills: []model.Bill{past}}))
	down := currentAlerts(alertInput{Bills: []model.Bill{past}, Gaps: []model.MailGap{{ID: uuid.New(), Since: time.Now(), NeedsReconnect: true}}}, today)
	require.Len(t, down, 2)
	assert.Contains(t, down[0].Body, "email sync isn't working", "an outage must not read as unpaid")
	assert.Equal(t, "Gmail needs reconnecting", down[1].Title)
	past.DueDate = "2026-03-09"
	assert.Empty(t, titles(alertInput{Bills: []model.Bill{past}}), "the bank gets a day")
	past.DueDate, past.Status = "2026-03-01", "paid"
	assert.Empty(t, titles(alertInput{Bills: []model.Bill{past}}))

	card := model.CardDue{StatementID: uuid.New(), AccountID: uuid.New(), Card: "ICICI", DueDate: "2026-03-11", Total: 9000, Paid: 4000, Remaining: 5000, Status: "due"}
	got := currentAlerts(alertInput{Cards: []model.CardDue{card}}, today)
	require.Len(t, got, 1)
	assert.Equal(t, "ICICI bill is due tomorrow", got[0].Title)
	assert.Equal(t, "₹5,000 left to pay. ₹4,000 of ₹9,000 is paid.", got[0].Body)
	card.Status = "paid"
	assert.Empty(t, titles(alertInput{Cards: []model.CardDue{card}}))

	due := "2026-03-01"
	owed := model.ExpectedPayment{ID: uuid.New(), Party: "Asha", Amount: 1000, Received: 400, DueDate: &due, Status: "overdue"}
	got = currentAlerts(alertInput{Owed: []model.ExpectedPayment{owed}}, today)
	require.Len(t, got, 1)
	assert.Equal(t, "₹600 was expected by 1 Mar. Worth checking with Asha.", got[0].Body)
}

func TestMonthReviewAlert(t *testing.T) {
	got := currentAlerts(alertInput{Overspent: 2}, "2026-03-04")
	require.Len(t, got, 1)
	assert.Equal(t, "review:2026-02", got[0].Key)
	assert.Equal(t, "Look over February", got[0].Title)
	assert.Empty(t, currentAlerts(alertInput{Overspent: 2}, "2026-03-15"))
}

type tokenRepo struct {
	repository.DevicePushTokenRepository
	tokens []model.DevicePushToken
}

func (r tokenRepo) GetByBudgetId(context.Context, uuid.UUID) ([]model.DevicePushToken, error) {
	return r.tokens, nil
}

type sentPushes struct{ got []client.ExpoPushMessage }

func (s *sentPushes) Send(_ context.Context, m []client.ExpoPushMessage) error {
	s.got = append(s.got, m...)
	return nil
}

func TestNotifyAlerts(t *testing.T) {
	me, other := uuid.New(), uuid.New()
	sent := &sentPushes{}
	push := NewPushNotificationService(tokenRepo{tokens: []model.DevicePushToken{{AuthUserID: me, ExpoPushToken: "me"}, {AuthUserID: other, ExpoPushToken: "other"}}}, sent)
	push.NotifyAlerts(context.Background(), uuid.New(), []model.Alert{{Title: "Gmail needs reconnecting", UserID: &me}})
	require.Len(t, sent.got, 1, "another member's mailbox isn't their business")
	assert.Equal(t, "me", sent.got[0].To)
	sent.got = nil
	push.NotifyAlerts(context.Background(), uuid.New(), []model.Alert{{Title: "A"}, {Title: "B"}, {Title: "C"}})
	require.Len(t, sent.got, 2, "one push each, not three")
	assert.Equal(t, "3 reminders", sent.got[0].Title)
}
