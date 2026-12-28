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

type mockPredictionService struct{ mock.Mock }

func (m *mockPredictionService) GetAll(ctx context.Context) ([]model.Prediction, error) {
	return result[[]model.Prediction](m.Called(ctx))
}

func (m *mockPredictionService) GetByTransactionID(ctx context.Context, transactionID uuid.UUID) (*model.TransactionPredictionDetails, error) {
	return result[*model.TransactionPredictionDetails](m.Called(ctx, transactionID))
}

func (m *mockPredictionService) Create(ctx context.Context, p model.Prediction) ([]model.Prediction, error) {
	return result[[]model.Prediction](m.Called(ctx, p))
}

func (m *mockPredictionService) Update(ctx context.Context, id uuid.UUID, p model.Prediction) error {
	return m.Called(ctx, id, p).Error(0)
}

func (m *mockPredictionService) DeleteById(ctx context.Context, id uuid.UUID) error {
	return m.Called(ctx, id).Error(0)
}

func (m *mockPredictionService) GetAllCipherPredictions(ctx context.Context) ([]model.CipherPredictionRecord, error) {
	return result[[]model.CipherPredictionRecord](m.Called(ctx))
}

func (m *mockPredictionService) CreateCipherPrediction(ctx context.Context, p model.CipherPredictionRecord) (*model.CipherPredictionRecord, error) {
	return result[*model.CipherPredictionRecord](m.Called(ctx, p))
}

func newPredictionHandler(svc *mockPredictionService) PredictionHandler {
	return PredictionHandler{Service: svc}
}

func TestPredictionHandler_List(t *testing.T) {
	runHandlerCases(t, newPredictionHandler, PredictionHandler.List, []handlerCase{
		{
			name: "returns_predictions",
			call: calls("GetAll").returning([]model.Prediction{{ID: uuid.New()}}, nil),
			want: http.StatusOK,
		},
		{
			name: "service_error_returns_500",
			call: calls("GetAll").returning(nil, assert.AnError),
			want: http.StatusInternalServerError,
		},
	})
}

func TestPredictionHandler_Create(t *testing.T) {
	runHandlerCases(t, newPredictionHandler, PredictionHandler.Create, []handlerCase{
		{
			name: "creates_prediction",
			call: calls("Create", mock.Anything).returning([]model.Prediction{{ID: uuid.New()}}, nil),
			body: model.Prediction{},
			want: http.StatusCreated,
		},
		{
			name: "service_error_returns_400",
			call: calls("Create", mock.Anything).returning(nil, assert.AnError),
			body: model.Prediction{},
			want: http.StatusBadRequest,
		},
		{name: "bind_error_returns_500", body: "not-json", want: http.StatusInternalServerError},
	})
}

func TestPredictionHandler_Update(t *testing.T) {
	id := uuid.New()
	runHandlerCases(t, newPredictionHandler, PredictionHandler.Update, []handlerCase{
		{
			name:   "updates_prediction",
			call:   calls("Update", id, mock.Anything).returning(nil),
			params: routeID(id),
			body:   model.Prediction{},
			want:   http.StatusOK,
		},
		{name: "missing_id_returns_400", body: model.Prediction{}, want: http.StatusBadRequest},
		{
			name:   "service_error_returns_400",
			call:   calls("Update", id, mock.Anything).returning(assert.AnError),
			params: routeID(id),
			body:   model.Prediction{},
			want:   http.StatusBadRequest,
		},
		{name: "bind_error_returns_500", params: routeID(id), body: "not-json", want: http.StatusInternalServerError},
	})
}

func TestPredictionHandler_DeleteById(t *testing.T) {
	id := uuid.New()
	runHandlerCases(t, newPredictionHandler, PredictionHandler.DeleteById, []handlerCase{
		{
			name:   "deletes_prediction",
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
