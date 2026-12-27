package handler

import (
	"context"
	"net/http"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type mockAccountService struct{ mock.Mock }

func (m *mockAccountService) GetAll(ctx context.Context) ([]model.Account, error) {
	return result[[]model.Account](m.Called(ctx))
}

func (m *mockAccountService) Search(ctx context.Context, query string) ([]model.Account, error) {
	return result[[]model.Account](m.Called(ctx, query))
}

func (m *mockAccountService) Create(ctx context.Context, account model.Account) (*model.Account, error) {
	return result[*model.Account](m.Called(ctx, account))
}

func (m *mockAccountService) Update(ctx context.Context, id uuid.UUID, account model.Account) (*model.Account, error) {
	return result[*model.Account](m.Called(ctx, id, account))
}

func newAccountHandler(svc *mockAccountService) AccountHandler {
	return AccountHandler{Service: svc}
}

func TestAccountHandler_List(t *testing.T) {
	runHandlerCases(t, newAccountHandler, AccountHandler.List, []handlerCase{
		{
			name: "returns_accounts",
			call: calls("GetAll").returning([]model.Account{{ID: uuid.New(), Name: "Checking"}}, nil),
			want: http.StatusOK,
		},
		{
			name: "service_error_returns_500",
			call: calls("GetAll").returning(nil, assert.AnError),
			want: http.StatusInternalServerError,
		},
	})
}

func TestAccountHandler_Search(t *testing.T) {
	runHandlerCases(t, newAccountHandler, AccountHandler.Search, []handlerCase{
		{
			name:  "returns_matching_accounts",
			call:  calls("Search", "savings").returning([]model.Account{{Name: "Savings"}}, nil),
			query: "name=savings",
			want:  http.StatusOK,
		},
		{
			name: "service_error_returns_400",
			call: calls("Search", mock.Anything).returning(nil, assert.AnError),
			want: http.StatusBadRequest,
		},
	})
}

func TestAccountHandler_Create(t *testing.T) {
	runHandlerCases(t, newAccountHandler, AccountHandler.Create, []handlerCase{
		{
			name: "creates_account",
			call: calls("Create", mock.MatchedBy(func(a model.Account) bool { return a.Name == "Savings" })).
				returning(&model.Account{ID: uuid.New(), Name: "Savings"}, nil),
			body: model.Account{Name: "Savings", Type: "savings"},
			want: http.StatusCreated,
		},
		{
			name: "service_error_returns_400",
			call: calls("Create", mock.Anything).returning(nil, assert.AnError),
			body: model.Account{Name: "X"},
			want: http.StatusBadRequest,
		},
		{name: "invalid_json_returns_500", body: "not-json", want: http.StatusInternalServerError},
	})
}
