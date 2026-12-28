package handler

import (
	"context"
	"net/http"
	"testing"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type mockBudgetService struct{ mock.Mock }

func (m *mockBudgetService) GetAll(ctx context.Context, userID uuid.UUID) ([]model.Budget, error) {
	return result[[]model.Budget](m.Called(ctx, userID))
}

func (m *mockBudgetService) Create(ctx context.Context, input model.CreateBudgetRequest, userID uuid.UUID) (*model.Budget, error) {
	return result[*model.Budget](m.Called(ctx, input, userID))
}

func (m *mockBudgetService) Update(ctx context.Context, userID, id uuid.UUID, req model.UpdateBudgetRequest) error {
	return m.Called(ctx, userID, id, req).Error(0)
}

func newBudgetHandler(svc *mockBudgetService) BudgetHandler {
	return BudgetHandler{Service: svc}
}

func TestBudgetHandler_List(t *testing.T) {
	userID := uuid.New()
	runHandlerCases(t, newBudgetHandler, BudgetHandler.List, []handlerCase{
		{
			name: "returns_budgets",
			call: calls("GetAll", userID).returning([]model.Budget{{ID: uuid.New(), Name: "Main"}}, nil),
			as:   asUser(userID),
			want: http.StatusOK,
		},
		{name: "no_user_returns_401", want: http.StatusUnauthorized},
		{
			name: "service_error_returns_500",
			call: calls("GetAll", userID).returning(nil, assert.AnError),
			as:   asUser(userID),
			want: http.StatusInternalServerError,
		},
	})
}

func TestBudgetHandler_Create(t *testing.T) {
	userID := uuid.New()
	runHandlerCases(t, newBudgetHandler, BudgetHandler.Create, []handlerCase{
		{
			name: "creates_budget",
			call: calls("Create", mock.MatchedBy(func(r model.CreateBudgetRequest) bool { return r.Name == "New" }), userID).
				returning(&model.Budget{ID: uuid.New(), Name: "New"}, nil),
			body: model.CreateBudgetRequest{Name: "New"},
			as:   asUser(userID),
			want: http.StatusCreated,
		},
		{name: "no_user_returns_401", body: model.CreateBudgetRequest{Name: "X"}, want: http.StatusUnauthorized},
		{
			name: "service_error_returns_400",
			call: calls("Create", mock.Anything, userID).returning(nil, assert.AnError),
			body: model.CreateBudgetRequest{Name: "X"},
			as:   asUser(userID),
			want: http.StatusBadRequest,
		},
		{name: "invalid_json_returns_400", body: "not-json", as: asUser(userID), want: http.StatusBadRequest},
	})
}

func TestBudgetHandler_UpdateById(t *testing.T) {
	id, userID := uuid.New(), uuid.New()
	runHandlerCases(t, newBudgetHandler, BudgetHandler.UpdateById, []handlerCase{
		{
			name:   "updates_budget",
			call:   calls("Update", userID, id, mock.Anything).returning(nil),
			params: routeID(id),
			body:   model.Budget{Name: "Updated"},
			as:     asUser(userID),
			want:   http.StatusOK,
		},
		{name: "no_user_returns_401", params: routeID(id), body: model.Budget{}, want: http.StatusUnauthorized},
		{name: "missing_id_returns_400", body: model.Budget{}, as: asUser(userID), want: http.StatusBadRequest},
		{
			name:   "invalid_uuid_returns_400",
			params: gin.Params{{Key: "id", Value: "bad-uuid"}},
			body:   model.Budget{},
			as:     asUser(userID),
			want:   http.StatusBadRequest,
		},
		{
			name: "service_status_is_kept",
			call: calls("Update", userID, id, mock.Anything).
				returning(errs.NewWith(errs.CodeBudgetForbidden, "only the owner", errs.WithStatus(http.StatusForbidden))),
			params: routeID(id),
			body:   model.Budget{Name: "X"},
			as:     asUser(userID),
			want:   http.StatusForbidden,
		},
		{
			name:   "service_error_returns_500",
			call:   calls("Update", userID, id, mock.Anything).returning(assert.AnError),
			params: routeID(id),
			body:   model.Budget{Name: "X"},
			as:     asUser(userID),
			want:   http.StatusInternalServerError,
		},
	})
}
