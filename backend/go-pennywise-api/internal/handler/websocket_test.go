package handler

import (
	"context"
	"net/http"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type mockWebsocketService struct{ mock.Mock }

func (m *mockWebsocketService) Connect(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	return m.Called(ctx, w, r).Error(0)
}

func (m *mockWebsocketService) SendNotification(ctx context.Context, budgetId uuid.UUID, eventName string, data any) error {
	return m.Called(ctx, budgetId, eventName, data).Error(0)
}

func (m *mockWebsocketService) Resync(ctx context.Context) { m.Called(ctx) }

func (m *mockWebsocketService) NotifyUser(ctx context.Context, budgetID, userID uuid.UUID, eventName string, data any) error {
	return m.Called(ctx, budgetID, userID, eventName, data).Error(0)
}

func (m *mockWebsocketService) GetSessions(ctx context.Context) service.WebsocketSessionsResponse {
	args := m.Called(ctx)
	return args.Get(0).(service.WebsocketSessionsResponse)
}

func (m *mockWebsocketService) SendTestEvent(ctx context.Context, eventName string, data any, roomID *string) error {
	return m.Called(ctx, eventName, data, roomID).Error(0)
}

func newWebsocketHandler(svc *mockWebsocketService) WebsocketHandler {
	return WebsocketHandler{Service: svc}
}

func TestWebsocketHandler_GetSessions(t *testing.T) {
	runHandlerCases(t, newWebsocketHandler, WebsocketHandler.GetSessions, []handlerCase{
		{
			name: "returns_sessions",
			call: calls("GetSessions").
				returning(service.WebsocketSessionsResponse{Count: 0, Sessions: []service.WebsocketSession{}}),
			want: http.StatusOK,
		},
	})
}

func TestWebsocketHandler_SendTestEvent(t *testing.T) {
	runHandlerCases(t, newWebsocketHandler, WebsocketHandler.SendTestEvent, []handlerCase{
		{
			name: "user_request_is_forbidden",
			body: map[string]any{"eventName": "pennywise::jobs::update"},
			want: http.StatusForbidden,
		},
		{name: "bind_error_returns_400", body: "not-json", as: asInternal, want: http.StatusBadRequest},
		{
			name: "service_error_returns_500",
			call: calls("SendTestEvent", "test-event", mock.Anything, (*string)(nil)).returning(assert.AnError),
			body: map[string]any{"eventName": "test-event", "data": nil},
			as:   asInternal,
			want: http.StatusInternalServerError,
		},
		{
			name: "success_returns_202",
			call: calls("SendTestEvent", "ping", mock.Anything, (*string)(nil)).returning(nil),
			body: map[string]any{"eventName": "ping", "data": "hello"},
			as:   asInternal,
			want: http.StatusAccepted,
		},
		{
			name: "passes_room_id",
			call: calls("SendTestEvent", "pennywise::agent::chat::stream", mock.Anything, new("chat/conversation-id")).
				returning(nil),
			body: map[string]any{"eventName": "pennywise::agent::chat::stream", "data": "hello", "roomId": "chat/conversation-id"},
			as:   asInternal,
			want: http.StatusAccepted,
		},
	})
}
