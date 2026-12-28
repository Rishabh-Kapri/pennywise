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

type mockTagService struct{ mock.Mock }

func (m *mockTagService) GetAll(ctx context.Context) ([]model.Tag, error) {
	return result[[]model.Tag](m.Called(ctx))
}

func (m *mockTagService) Search(ctx context.Context, query string) ([]model.Tag, error) {
	return result[[]model.Tag](m.Called(ctx, query))
}

func (m *mockTagService) GetById(ctx context.Context, id uuid.UUID) (*model.Tag, error) {
	return result[*model.Tag](m.Called(ctx, id))
}

func (m *mockTagService) Create(ctx context.Context, tag model.Tag) (*model.Tag, error) {
	return result[*model.Tag](m.Called(ctx, tag))
}

func (m *mockTagService) Update(ctx context.Context, id uuid.UUID, tag model.Tag) error {
	return m.Called(ctx, id, tag).Error(0)
}

func (m *mockTagService) DeleteById(ctx context.Context, id uuid.UUID) error {
	return m.Called(ctx, id).Error(0)
}

func newTagHandler(svc *mockTagService) TagHandler {
	return TagHandler{Service: svc}
}

func TestTagHandler_List(t *testing.T) {
	runHandlerCases(t, newTagHandler, TagHandler.List, []handlerCase{
		{
			name: "returns_tags",
			call: calls("GetAll").returning([]model.Tag{{Name: "urgent"}}, nil),
			want: http.StatusOK,
		},
		{
			name: "service_error_returns_500",
			call: calls("GetAll").returning(nil, assert.AnError),
			want: http.StatusInternalServerError,
		},
	})
}

func TestTagHandler_Search(t *testing.T) {
	runHandlerCases(t, newTagHandler, TagHandler.Search, []handlerCase{
		{
			name:  "returns_matching_tags",
			call:  calls("Search", "urg").returning([]model.Tag{{Name: "urgent"}}, nil),
			query: "name=urg",
			want:  http.StatusOK,
		},
		{
			name: "service_error_returns_500",
			call: calls("Search", mock.Anything).returning(nil, assert.AnError),
			want: http.StatusInternalServerError,
		},
	})
}

func TestTagHandler_Create(t *testing.T) {
	runHandlerCases(t, newTagHandler, TagHandler.Create, []handlerCase{
		{
			name: "creates_tag",
			call: calls("Create", mock.Anything).returning(&model.Tag{ID: uuid.New(), Name: "bills"}, nil),
			body: model.Tag{Name: "bills"},
			want: http.StatusCreated,
		},
		{
			name: "service_error_returns_400",
			call: calls("Create", mock.Anything).returning(nil, assert.AnError),
			body: model.Tag{Name: "X"},
			want: http.StatusBadRequest,
		},
		{name: "invalid_json_returns_400", body: "not-json", want: http.StatusBadRequest},
	})
}

func TestTagHandler_Update(t *testing.T) {
	id := uuid.New()
	runHandlerCases(t, newTagHandler, TagHandler.Update, []handlerCase{
		{
			name:   "updates_tag",
			call:   calls("Update", id, mock.Anything).returning(nil),
			params: routeID(id),
			body:   model.Tag{Name: "Updated"},
			want:   http.StatusOK,
		},
		{name: "missing_id_returns_400", body: model.Tag{}, want: http.StatusBadRequest},
		{
			name:   "invalid_uuid_returns_400",
			params: gin.Params{{Key: "id", Value: "not-uuid"}},
			body:   model.Tag{},
			want:   http.StatusBadRequest,
		},
		{
			name:   "service_error_returns_500",
			call:   calls("Update", id, mock.Anything).returning(assert.AnError),
			params: routeID(id),
			body:   model.Tag{Name: "X"},
			want:   http.StatusInternalServerError,
		},
		{name: "bind_error_returns_400", params: routeID(id), body: "not-json", want: http.StatusBadRequest},
	})
}

func TestTagHandler_DeleteById(t *testing.T) {
	id := uuid.New()
	runHandlerCases(t, newTagHandler, TagHandler.DeleteById, []handlerCase{
		{name: "deletes_tag", call: calls("DeleteById", id).
			returning(nil), params: routeID(id), want: http.StatusOK},
		{name: "missing_id_returns_400", want: http.StatusBadRequest},
		{
			name:   "service_error_returns_500",
			call:   calls("DeleteById", id).returning(assert.AnError),
			params: routeID(id),
			want:   http.StatusInternalServerError,
		},
	})
}
