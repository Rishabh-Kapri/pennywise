package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type mailOwners struct {
	repository.DocumentSharing
	owner uuid.UUID
}

func (m mailOwners) Shared(context.Context, uuid.UUID) (uuid.UUID, map[uuid.UUID]map[string]bool, error) {
	return m.owner, nil, nil
}

func (m mailOwners) MailOwners(context.Context, uuid.UUID) (map[string]uuid.UUID, error) {
	return map[string]uuid.UUID{"me@example.test": m.owner}, nil
}

// A service sees the messages of the member it asks for, and none for another.
func TestWaitingMessages(t *testing.T) {
	budget, owner := uuid.New(), uuid.New()
	ctx := utils.WithBudgetID(context.Background(), budget)
	messages := newFakeMessages()
	messages.rows[model.InboundMessageKey{BudgetID: budget, ExternalID: "1"}] = &model.InboundMessage{
		ID: uuid.New(), BudgetID: budget, Source: model.MessageSourceEmail, MailAccount: "me@example.test", Status: model.InboundMessageNeedsReview,
		Reason: "SECRET reason", Review: &model.MessageReview{Reason: model.ReviewReasonPossibleDuplicate, Text: "SECRET text", Draft: &model.TransactionCreatePayload{
			Verdict: model.MessageVerdict{Type: "debit"}, DisplayText: "SECRET text",
			Entities: model.MessageEntities{Merchant: "Acme", Amount: 3000, Account: "SECRET 1234", Date: time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)}}},
	}
	policy := NewDocumentAccessPolicy(mailOwners{owner: owner}, nil, nil)
	as := func(user uuid.UUID) model.WaitingMessages {
		ctx, err := policy.As(ctx, user)
		require.NoError(t, err)
		got, err := NewInboundMessageService(messages).Waiting(ctx)
		require.NoError(t, err)
		return got
	}
	got := as(owner)
	require.Equal(t, 1, got.Count)
	require.Len(t, got.Items, 1)
	item := got.Items[0]
	require.Equal(t, []any{"Acme", 3000., "debit", "2026-12-28", model.ReviewReasonPossibleDuplicate}, []any{item.Merchant, item.Amount, item.Direction, item.Date, item.Reason})
	raw, _ := json.Marshal(got)
	require.NotContains(t, string(raw), "SECRET")
	require.Empty(t, as(uuid.New()).Items, "someone else's private mail")
}
