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

type mockCategoryGroupService struct{ mock.Mock }

func (m *mockCategoryGroupService) GetAll(ctx context.Context, month string) ([]model.CategoryGroup, error) {
	return result[[]model.CategoryGroup](m.Called(ctx, month))
}

func (m *mockCategoryGroupService) Create(ctx context.Context, cg model.CategoryGroup) (*model.CategoryGroup, error) {
	return result[*model.CategoryGroup](m.Called(ctx, cg))
}

func (m *mockCategoryGroupService) Update(ctx context.Context, id uuid.UUID, cg model.CategoryGroup) error {
	return m.Called(ctx, id, cg).Error(0)
}

func (m *mockCategoryGroupService) DeleteById(ctx context.Context, id uuid.UUID) error {
	return m.Called(ctx, id).Error(0)
}

func newCategoryGroupHandler(svc *mockCategoryGroupService) CategoryGroupHandler {
	return CategoryGroupHandler{Service: svc}
}

func TestCategoryGroupHandler_List(t *testing.T) {
	runHandlerCases(t, newCategoryGroupHandler, CategoryGroupHandler.List, []handlerCase{
		{
			name:  "returns_groups",
			call:  calls("GetAll", "2025-01").returning([]model.CategoryGroup{{Name: "Food"}}, nil),
			query: "month=2025-01",
			want:  http.StatusOK,
		},
		{
			name: "service_error_returns_500",
			call: calls("GetAll", mock.Anything).returning(nil, assert.AnError),
			want: http.StatusInternalServerError,
		},
	})
}

func TestCategoryGroupHandler_Create(t *testing.T) {
	runHandlerCases(t, newCategoryGroupHandler, CategoryGroupHandler.Create, []handlerCase{
		{
			name: "creates_group",
			call: calls("Create", mock.MatchedBy(func(cg model.CategoryGroup) bool { return cg.Name == "Travel" })).
				returning(&model.CategoryGroup{ID: uuid.New(), Name: "Travel"}, nil),
			body: model.CategoryGroup{Name: "Travel"},
			want: http.StatusCreated,
		},
		{
			name: "service_error_returns_400",
			call: calls("Create", mock.Anything).returning(nil, assert.AnError),
			body: model.CategoryGroup{Name: "X"},
			want: http.StatusBadRequest,
		},
		{name: "invalid_json_returns_500", body: "not-json", want: http.StatusInternalServerError},
	})
}

func TestCategoryGroupHandler_Update(t *testing.T) {
	id := uuid.New()
	runHandlerCases(t, newCategoryGroupHandler, CategoryGroupHandler.Update, []handlerCase{
		{
			name:   "updates_group",
			call:   calls("Update", id, mock.Anything).returning(nil),
			params: routeID(id),
			body:   model.CategoryGroup{Name: "New"},
			want:   http.StatusOK,
		},
		{name: "missing_id_returns_400", body: model.CategoryGroup{}, want: http.StatusBadRequest},
		{
			name:   "invalid_uuid_returns_400",
			params: gin.Params{{Key: "id", Value: "not-uuid"}},
			body:   model.CategoryGroup{},
			want:   http.StatusBadRequest,
		},
		{
			name:   "service_error_returns_400",
			call:   calls("Update", id, mock.Anything).returning(assert.AnError),
			params: routeID(id),
			body:   model.CategoryGroup{Name: "X"},
			want:   http.StatusBadRequest,
		},
		{name: "bind_error_returns_400", params: routeID(id), body: "not-json", want: http.StatusBadRequest},
	})
}

func TestCategoryGroupHandler_DeleteById(t *testing.T) {
	id := uuid.New()
	runHandlerCases(t, newCategoryGroupHandler, CategoryGroupHandler.DeleteById, []handlerCase{
		{
			name:   "deletes_group",
			call:   calls("DeleteById", id).returning(nil),
			params: routeID(id),
			want:   http.StatusOK,
		},
		{name: "missing_id_returns_400", want: http.StatusBadRequest},
		{
			name:   "service_error_returns_400",
			call:   calls("DeleteById", id).returning(assert.AnError),
			params: routeID(id),
			want:   http.StatusBadRequest,
		},
	})
}
