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

type mockAPIKeyService struct{ mock.Mock }

func (m *mockAPIKeyService) Generate() (string, string, error) {
	args := m.Called()
	return args.String(0), args.String(1), args.Error(2)
}

func (m *mockAPIKeyService) Create(ctx context.Context, apiKey *model.APIKey) (string, error) {
	args := m.Called(ctx, apiKey)
	return args.String(0), args.Error(1)
}

func (m *mockAPIKeyService) GetAll(ctx context.Context) ([]model.APIKey, error) {
	return result[[]model.APIKey](m.Called(ctx))
}

func (m *mockAPIKeyService) Revoke(ctx context.Context, keyID string) error {
	return m.Called(ctx, keyID).Error(0)
}

func (m *mockAPIKeyService) GetByKeyID(ctx context.Context, keyID string) (*model.APIKey, error) {
	return result[*model.APIKey](m.Called(ctx, keyID))
}

func (m *mockAPIKeyService) GetByHash(ctx context.Context, fullKey string) (*model.APIKey, error) {
	return result[*model.APIKey](m.Called(ctx, fullKey))
}

func (m *mockAPIKeyService) UpdateLastUsed(ctx context.Context, id uuid.UUID) error {
	return m.Called(ctx, id).Error(0)
}

func newAPIKeyHandler(svc *mockAPIKeyService) APIKeyHandler {
	return APIKeyHandler{Service: svc}
}

func TestAPIKeyHandler_Create(t *testing.T) {
	runHandlerCases(t, newAPIKeyHandler, APIKeyHandler.Create, []handlerCase{
		{
			name: "creates_key",
			call: calls("Create", mock.Anything).returning("full-key-value", nil),
			body: model.APIKey{Name: "my-key"},
			want: http.StatusCreated,
		},
		{
			name: "service_error_returns_400",
			call: calls("Create", mock.Anything).returning("", assert.AnError),
			body: model.APIKey{Name: "x"},
			want: http.StatusBadRequest,
		},
		{name: "invalid_json_returns_500", body: "not-json", want: http.StatusInternalServerError},
	})
}

func TestAPIKeyHandler_GetByKeyID(t *testing.T) {
	runHandlerCases(t, newAPIKeyHandler, APIKeyHandler.GetByKeyID, []handlerCase{
		{
			name:   "returns_key",
			call:   calls("GetByKeyID", "abc").returning(&model.APIKey{ID: uuid.New(), Name: "k"}, nil),
			params: gin.Params{{Key: "keyID", Value: "abc"}},
			want:   http.StatusOK,
		},
		{name: "missing_keyID_returns_400", want: http.StatusBadRequest},
		{
			name:   "service_error_returns_400",
			call:   calls("GetByKeyID", "bad").returning(nil, assert.AnError),
			params: gin.Params{{Key: "keyID", Value: "bad"}},
			want:   http.StatusBadRequest,
		},
	})
}
