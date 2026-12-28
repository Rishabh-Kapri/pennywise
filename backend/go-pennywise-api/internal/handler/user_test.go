package handler

import (
	"context"
	"net/http"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type mockUserService struct{ mock.Mock }

func (m *mockUserService) Search(ctx context.Context, query string) ([]model.User, error) {
	return result[[]model.User](m.Called(ctx, query))
}

func (m *mockUserService) Update(ctx context.Context, user model.User) (*model.User, error) {
	return result[*model.User](m.Called(ctx, user))
}

func newUserHandler(svc *mockUserService) UserHandler {
	return UserHandler{Service: svc}
}

func TestUserHandler_Search(t *testing.T) {
	runHandlerCases(t, newUserHandler, UserHandler.Search, []handlerCase{
		{
			name:  "returns_users",
			call:  calls("Search", "alice").returning([]model.User{{Email: "alice@example.com"}}, nil),
			query: "email=alice",
			want:  http.StatusOK,
		},
		{
			name: "service_error_returns_400",
			call: calls("Search", mock.Anything).returning(nil, assert.AnError),
			want: http.StatusBadRequest,
		},
	})
}

func TestUserHandler_Update(t *testing.T) {
	runHandlerCases(t, newUserHandler, UserHandler.Update, []handlerCase{
		{
			name: "updates_user",
			call: calls("Update", mock.Anything).returning(&model.User{Email: "alice@example.com"}, nil),
			body: model.User{Email: "alice@example.com"},
			want: http.StatusOK,
		},
		{
			name: "service_error_returns_400",
			call: calls("Update", mock.Anything).returning(nil, assert.AnError),
			body: model.User{Email: "x@x.com"},
			want: http.StatusBadRequest,
		},
		{name: "invalid_json_returns_400", body: "not-json", want: http.StatusBadRequest},
	})
}
