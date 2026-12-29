package handler

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// mailboxes records whose messages were asked for.
type mailboxes struct {
	repository.InboundMessageRepository
	repository.DocumentSharing
	asked []string
}

func (m *mailboxes) List(_ context.Context, _ uuid.UUID, _ model.InboundMessageStatus, _ int, of []string) ([]model.InboundMessage, error) {
	m.asked = of
	return nil, nil
}

func (m *mailboxes) CountByStatus(context.Context, uuid.UUID, []string) (map[model.InboundMessageStatus]int, error) {
	return nil, nil
}

func (m *mailboxes) Shared(context.Context, uuid.UUID) (uuid.UUID, map[uuid.UUID]map[string]bool, error) {
	return uuid.New(), nil, nil
}

func (m *mailboxes) MailOwners(context.Context, uuid.UUID) (map[string]uuid.UUID, error) {
	return nil, nil
}

func TestWaitingAnswersForTheMemberAServiceNames(t *testing.T) {
	user := uuid.New()
	ask := func(user *uuid.UUID) (int, []string) {
		store := &mailboxes{}
		h := InboundMessageHandler{Service: service.NewInboundMessageService(store), Access: service.NewDocumentAccessPolicy(store, nil, nil)}
		w, c := makeReq("GET", "/", nil)
		ctx := utils.WithRequestMetadata(utils.WithBudgetID(c.Request.Context(), uuid.New()), utils.RequestMetadata{InternalRequest: true, VerifiedInternal: true})
		if user != nil {
			ctx = utils.WithUserID(ctx, *user)
		}
		c.Request = c.Request.WithContext(utils.WithBudgetID(ctx, uuid.New()))
		h.Waiting(c)
		return w.Code, store.asked
	}
	code, asked := ask(&user)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, []string{"sms:" + user.String()}, asked)
	code, asked = ask(nil)
	require.Equal(t, http.StatusInternalServerError, code, "no member, no answer: an empty list would say nothing waits")
	require.Nil(t, asked)
}
