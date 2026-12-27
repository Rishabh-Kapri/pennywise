package handler

import (
	"context"
	"net/http"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type mockCategoryService struct{ mock.Mock }

func (m *mockCategoryService) GetAll(ctx context.Context) ([]model.Category, error) {
	return result[[]model.Category](m.Called(ctx))
}

func (m *mockCategoryService) GetInflowBalance(ctx context.Context) (float64, error) {
	return result[float64](m.Called(ctx))
}

func (m *mockCategoryService) Search(ctx context.Context, query string) ([]model.Category, error) {
	return result[[]model.Category](m.Called(ctx, query))
}

func (m *mockCategoryService) GetById(ctx context.Context, id uuid.UUID) (*model.Category, error) {
	return result[*model.Category](m.Called(ctx, id))
}

func (m *mockCategoryService) Create(ctx context.Context, cat model.Category) (*model.Category, error) {
	return result[*model.Category](m.Called(ctx, cat))
}

func (m *mockCategoryService) DeleteById(ctx context.Context, id uuid.UUID) error {
	return m.Called(ctx, id).Error(0)
}

func (m *mockCategoryService) Update(ctx context.Context, id uuid.UUID, cat model.Category) error {
	return m.Called(ctx, id, cat).Error(0)
}

func (m *mockCategoryService) UpdateMonthlyBudget(ctx context.Context, categoryId uuid.UUID, newBudgeted float64, month string) error {
	return m.Called(ctx, categoryId, newBudgeted, month).Error(0)
}

func (m *mockCategoryService) UpdateDetails(ctx context.Context, id uuid.UUID, details model.CategoryDetailsUpdate) error {
	return m.Called(ctx, id, details).Error(0)
}

func (m *mockCategoryService) SuggestDescription(ctx context.Context, id uuid.UUID) (string, error) {
	args := m.Called(ctx, id)
	return args.String(0), args.Error(1)
}

func newCategoryHandler(svc *mockCategoryService) CategoryHandler {
	return CategoryHandler{Service: svc}
}

func TestCategoryHandler_List(t *testing.T) {
	runHandlerCases(t, newCategoryHandler, CategoryHandler.List, []handlerCase{
		{
			name: "returns_categories",
			call: calls("GetAll").returning([]model.Category{{Name: "Food"}}, nil),
			want: http.StatusOK,
		},
		{
			name: "service_error_returns_500",
			call: calls("GetAll").returning(nil, assert.AnError),
			want: http.StatusInternalServerError,
		},
	})
}

func TestCategoryHandler_GetInflowBalance(t *testing.T) {
	runHandlerCases(t, newCategoryHandler, CategoryHandler.GetInflowBalance, []handlerCase{
		{name: "returns_balance", call: calls("GetInflowBalance").returning(1500.0, nil), want: http.StatusOK},
		{
			name: "service_error_returns_400",
			call: calls("GetInflowBalance").returning(0.0, assert.AnError),
			want: http.StatusBadRequest,
		},
	})
}

func TestCategoryHandler_Create(t *testing.T) {
	runHandlerCases(t, newCategoryHandler, CategoryHandler.Create, []handlerCase{
		{
			name: "creates_category",
			call: calls("Create", mock.Anything).returning(&model.Category{ID: uuid.New(), Name: "Transport"}, nil),
			body: model.Category{Name: "Transport"},
			want: http.StatusCreated,
		},
		{
			name: "service_error_returns_400",
			call: calls("Create", mock.Anything).returning(nil, assert.AnError),
			body: model.Category{Name: "X"},
			want: http.StatusBadRequest,
		},
	})
}

func TestCategoryHandler_GetById(t *testing.T) {
	id := uuid.New()
	runHandlerCases(t, newCategoryHandler, CategoryHandler.GetById, []handlerCase{
		{
			name:   "returns_category",
			call:   calls("GetById", id).returning(&model.Category{ID: id, Name: "Food"}, nil),
			params: routeID(id),
			want:   http.StatusOK,
		},
		{name: "missing_id_returns_400", want: http.StatusBadRequest},
		{
			name:   "service_error_returns_500",
			call:   calls("GetById", id).returning(nil, assert.AnError),
			params: routeID(id),
			want:   http.StatusInternalServerError,
		},
	})
}

func TestCategoryHandler_DeleteById(t *testing.T) {
	id := uuid.New()
	runHandlerCases(t, newCategoryHandler, CategoryHandler.DeleteById, []handlerCase{
		{
			name:   "deletes_category",
			call:   calls("DeleteById", id).returning(nil),
			params: routeID(id),
			want:   http.StatusOK,
		},
		{name: "missing_id_returns_400", want: http.StatusBadRequest},
		{
			name:   "service_error_returns_500",
			call:   calls("DeleteById", id).returning(assert.AnError),
			params: routeID(id),
			want:   http.StatusInternalServerError,
		},
	})
}

func TestCategoryHandler_Update(t *testing.T) {
	id := uuid.New()
	runHandlerCases(t, newCategoryHandler, CategoryHandler.Update, []handlerCase{
		{name: "bind_error_returns_500", params: routeID(id), body: "not-json", want: http.StatusInternalServerError},
		{
			name:   "updates_category",
			call:   calls("Update", id, mock.Anything).returning(nil),
			params: routeID(id),
			body:   model.Category{Name: "Updated"},
			want:   http.StatusOK,
		},
		{name: "missing_id_returns_400", body: model.Category{Name: "X"}, want: http.StatusBadRequest},
		{
			name:   "invalid_id_returns_500",
			params: gin.Params{{Key: "id", Value: "not-a-uuid"}},
			body:   model.Category{Name: "X"},
			want:   http.StatusInternalServerError,
		},
		{
			name:   "service_error_returns_500",
			call:   calls("Update", id, mock.Anything).returning(assert.AnError),
			params: routeID(id),
			body:   model.Category{Name: "Updated"},
			want:   http.StatusInternalServerError,
		},
	})
}

func TestCategoryHandler_UpdateBudget(t *testing.T) {
	id := uuid.New()
	runHandlerCases(t, newCategoryHandler, CategoryHandler.UpdateBudget, []handlerCase{
		{
			name:   "bind_error_returns_400",
			params: gin.Params{{Key: "id", Value: id.String()}, {Key: "month", Value: "2025-01"}},
			body:   "not-json",
			want:   http.StatusBadRequest,
		},
		{
			name:   "updates_budget",
			call:   calls("UpdateMonthlyBudget", id, 200.0, "2025-01").returning(nil),
			params: gin.Params{{Key: "id", Value: id.String()}, {Key: "month", Value: "2025-01"}},
			body:   model.MonthlyBudget{Budgeted: 200.0},
			want:   http.StatusOK,
		},
		{
			name:   "missing_id_returns_400",
			params: gin.Params{{Key: "month", Value: "2025-01"}},
			body:   model.MonthlyBudget{Budgeted: 100.0},
			want:   http.StatusBadRequest,
		},
		{
			name:   "missing_month_returns_400",
			params: routeID(id),
			body:   model.MonthlyBudget{Budgeted: 100.0},
			want:   http.StatusBadRequest,
		},
		{
			name:   "service_error",
			call:   calls("UpdateMonthlyBudget", id, 100.0, "2025-01").returning(assert.AnError),
			params: gin.Params{{Key: "id", Value: id.String()}, {Key: "month", Value: "2025-01"}},
			body:   model.MonthlyBudget{Budgeted: 100.0},
			want:   http.StatusInternalServerError,
		},
	})
}

func TestCategoryHandler_Search(t *testing.T) {
	runHandlerCases(t, newCategoryHandler, CategoryHandler.Search, []handlerCase{
		{
			name:  "returns_results",
			call:  calls("Search", "gro").returning([]model.Category{{Name: "Groceries"}}, nil),
			query: "name=gro",
			want:  http.StatusOK,
		},
		{
			name:  "service_error_returns_400",
			call:  calls("Search", "bad").returning(nil, assert.AnError),
			query: "name=bad",
			want:  http.StatusBadRequest,
		},
	})
}
