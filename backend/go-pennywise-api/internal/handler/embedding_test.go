package handler

import (
	"context"
	"net/http"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type mockEmbeddingService struct{ mock.Mock }

func (m *mockEmbeddingService) Get(ctx context.Context, docType string, queryStr string, limit int64) ([]model.Embedding, error) {
	return result[[]model.Embedding](m.Called(ctx, docType, queryStr, limit))
}

func (m *mockEmbeddingService) Create(ctx context.Context, data model.Embedding) error {
	return m.Called(ctx, data).Error(0)
}

func newEmbeddingHandler(svc *mockEmbeddingService) EmbeddingHandler {
	return EmbeddingHandler{Service: svc}
}

func TestEmbeddingHandler_Search(t *testing.T) {
	runHandlerCases(t, newEmbeddingHandler, EmbeddingHandler.Search, []handlerCase{
		{
			name:  "success_returns_200",
			call:  calls("Get", "journal_bullet", "foo", int64(5)).returning([]model.Embedding{}, nil),
			query: "query=foo",
			want:  http.StatusOK,
		},
		{name: "limit_parse_error_returns_400", query: "limit=notanumber", want: http.StatusBadRequest},
		{
			name:  "service_error_returns_400",
			call:  calls("Get", "journal_bullet", "q", int64(5)).returning(nil, assert.AnError),
			query: "query=q",
			want:  http.StatusBadRequest,
		},
		{
			name:  "custom_doctype_returns_200",
			call:  calls("Get", "custom", "x", int64(5)).returning([]model.Embedding{}, nil),
			query: "query=x&type=custom",
			want:  http.StatusOK,
		},
	})
}

func TestEmbeddingHandler_Create(t *testing.T) {
	runHandlerCases(t, newEmbeddingHandler, EmbeddingHandler.Create, []handlerCase{
		{
			name: "success_returns_200",
			call: calls("Create", mock.Anything).returning(nil),
			body: model.Embedding{},
			want: http.StatusOK,
		},
		{name: "bind_error_returns_400", body: "not-json", want: http.StatusBadRequest},
		{
			name: "service_error_returns_400",
			call: calls("Create", mock.Anything).returning(assert.AnError),
			body: model.Embedding{},
			want: http.StatusBadRequest,
		},
	})
}
