package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type mockTransactionService struct{ mock.Mock }

func (m *mockTransactionService) GetAll(ctx context.Context) ([]model.Transaction, error) {
	return result[[]model.Transaction](m.Called(ctx))
}

func (m *mockTransactionService) GetAllNormalized(ctx context.Context, filter *model.TransactionFilter) (model.PaginatedResponse[model.Transaction], error) {
	return result[model.PaginatedResponse[model.Transaction]](m.Called(ctx, filter))
}

func (m *mockTransactionService) GetFacets(ctx context.Context, filter *model.TransactionFilter) (model.TransactionFacets, error) {
	return result[model.TransactionFacets](m.Called(ctx, filter))
}

func (m *mockTransactionService) Update(
	ctx context.Context, id uuid.UUID, txn model.Transaction, ifMatch *int64,
) (int64, error) {
	return result[int64](m.Called(ctx, id, txn, ifMatch))
}

func (m *mockTransactionService) UpdateStatus(
	ctx context.Context, id uuid.UUID, status model.TransactionStatus, ifMatch *int64,
) (int64, error) {
	return result[int64](m.Called(ctx, id, status, ifMatch))
}

func (m *mockTransactionService) UpdateLocation(
	ctx context.Context, id uuid.UUID, req model.TransactionLocationReq, ifMatch *int64,
) (*model.Transaction, error) {
	return result[*model.Transaction](m.Called(ctx, id, req, ifMatch))
}

func (m *mockTransactionService) Create(ctx context.Context, txn model.Transaction) ([]model.Transaction, error) {
	return result[[]model.Transaction](m.Called(ctx, txn))
}

func (m *mockTransactionService) BulkDelete(ctx context.Context, ids []uuid.UUID, versions map[uuid.UUID]int64) (int, error) {
	args := m.Called(ctx, ids, versions)
	return args.Int(0), args.Error(1)
}

func (m *mockTransactionService) DeleteById(ctx context.Context, id uuid.UUID, ifMatch *int64) error {
	return m.Called(ctx, id, ifMatch).Error(0)
}

func (*mockTransactionService) BulkApprove(context.Context, map[uuid.UUID]int64) error {
	panic("unexpected bulk approval")
}

func newTransactionHandler(m *mockTransactionService) TransactionHandler {
	return TransactionHandler{Queries: m, Writer: m, Review: m, Locations: m, Deletion: m}
}

func TestTransactionHandler_List(t *testing.T) {
	runHandlerCases(t, newTransactionHandler, TransactionHandler.List, []handlerCase{
		{
			name: "returns_transactions",
			call: calls("GetAll").returning([]model.Transaction{{ID: uuid.New()}}, nil),
			want: http.StatusOK,
		},
		{
			name: "service_error_returns_500",
			call: calls("GetAll").returning(nil, assert.AnError),
			want: http.StatusInternalServerError,
		},
	})
}

func TestTransactionHandler_ListNormalized(t *testing.T) {
	runHandlerCases(t, newTransactionHandler, TransactionHandler.ListNormalized, []handlerCase{
		{
			name: "returns_normalized_transactions",
			call: calls("GetAllNormalized", mock.Anything).
				returning(model.PaginatedResponse[model.Transaction]{}, nil),
			want: http.StatusOK,
		},
		{name: "invalid_limit_returns_400", query: "limit=bad", want: http.StatusBadRequest},
		{
			name: "service_error_returns_500",
			call: calls("GetAllNormalized", mock.Anything).
				returning(model.PaginatedResponse[model.Transaction]{}, assert.AnError),
			want: http.StatusInternalServerError,
		},
		{name: "invalid_accountId_returns_400", query: "accountId=not-a-uuid", want: http.StatusBadRequest},
	})
}

func TestTransactionHandler_Facets(t *testing.T) {
	category := uuid.New()
	facets := model.TransactionFacets{Payees: []model.TransactionFacet{{ID: uuid.New(), Count: 3}}}
	sameFilters := func(f *model.TransactionFilter) bool {
		return len(f.CategoryIDs) == 1 && f.CategoryIDs[0] == category && f.StartDate != nil && *f.StartDate == "2026-01-01"
	}
	runHandlerCases(t, newTransactionHandler, TransactionHandler.Facets, []handlerCase{
		{
			name:  "passes_the_list_filters",
			call:  calls("GetFacets", mock.MatchedBy(sameFilters)).returning(facets, nil),
			query: "categoryId=" + category.String() + "&startDate=2026-01-01",
			want:  http.StatusOK,
			has:   `"count":3`,
		},
		{name: "bad_id_returns_400", query: "payeeId=not-a-uuid", want: http.StatusBadRequest},
		{
			name: "service_error_returns_500",
			call: calls("GetFacets", mock.Anything).returning(model.TransactionFacets{}, assert.AnError),
			want: http.StatusInternalServerError,
		},
	})
}

func TestTransactionHandler_Create(t *testing.T) {
	runHandlerCases(t, newTransactionHandler, TransactionHandler.Create, []handlerCase{
		{
			name: "creates_transaction",
			call: calls("Create", mock.Anything).returning([]model.Transaction{{ID: uuid.New()}}, nil),
			body: model.Transaction{Amount: -100, Date: "2025-01-01"},
			want: http.StatusCreated,
		},
		{
			name: "service_error_returns_400",
			call: calls("Create", mock.Anything).returning(nil, assert.AnError),
			body: model.Transaction{Amount: -100},
			want: http.StatusBadRequest,
		},
		{name: "bad_json_returns_400", body: "not-json", want: http.StatusBadRequest},
	})
}

func TestTransactionHandler_Update(t *testing.T) {
	id := uuid.New()
	runHandlerCases(t, newTransactionHandler, TransactionHandler.Update, []handlerCase{
		{
			name:   "updates_transaction",
			call:   calls("Update", id, mock.Anything, (*int64)(nil)).returning(int64(2), nil),
			params: routeID(id),
			body:   model.Transaction{Amount: -200},
			want:   http.StatusOK,
		},
		{name: "missing_id_returns_400", body: model.Transaction{}, want: http.StatusBadRequest},
		{
			name:   "service_error_returns_400",
			call:   calls("Update", id, mock.Anything, mock.Anything).returning(int64(0), assert.AnError),
			params: routeID(id),
			body:   model.Transaction{Amount: -200},
			want:   http.StatusBadRequest,
		},
		{name: "bad_json_returns_400", params: routeID(id), body: "not-json", want: http.StatusBadRequest},
		{
			name:   "service_error",
			call:   calls("Update", id, mock.Anything, mock.Anything).returning(int64(0), assert.AnError),
			params: routeID(id),
			body:   model.Transaction{},
			want:   http.StatusBadRequest,
		},
	})
}

func TestTransactionHandler_UpdateStatus(t *testing.T) {
	id := uuid.New()
	runHandlerCases(t, newTransactionHandler, TransactionHandler.UpdateStatus, []handlerCase{
		{
			name: "updates_status",
			call: calls("UpdateStatus", id, model.TransactionStatusApproved, (*int64)(nil)).
				returning(int64(2), nil),
			params: routeID(id),
			body:   model.TransactionStatusReq{Status: model.TransactionStatusApproved},
			want:   http.StatusOK,
		},
		{
			name:   "service_error_returns_400",
			call:   calls("UpdateStatus", id, mock.Anything, mock.Anything).returning(int64(0), assert.AnError),
			params: routeID(id),
			body:   model.TransactionStatusReq{Status: model.TransactionStatusRejected},
			want:   http.StatusBadRequest,
		},
		{
			name: "move_not_allowed_returns_409",
			call: calls("UpdateStatus", id, mock.Anything, mock.Anything).
				returning(int64(0), errs.New(errs.CodeTransactionInvalidStatus, "a MANUAL transaction can't be marked APPROVED")),
			params: routeID(id),
			body:   model.TransactionStatusReq{Status: model.TransactionStatusApproved},
			want:   http.StatusConflict,
			has:    string(errs.CodeTransactionInvalidStatus),
		},
		{name: "missing_id_returns_400", body: model.TransactionStatusReq{}, want: http.StatusBadRequest},
		{name: "bad_json_returns_400", params: routeID(id), body: "not-json", want: http.StatusBadRequest},
		{
			name: "service_error",
			call: calls("UpdateStatus", id, model.TransactionStatusApproved, mock.Anything).
				returning(int64(0), assert.AnError),
			params: routeID(id),
			body:   model.TransactionStatusReq{Status: model.TransactionStatusApproved},
			want:   http.StatusBadRequest,
		},
	})
}

func TestTransactionHandler_DeleteById(t *testing.T) {
	id := uuid.New()
	runHandlerCases(t, newTransactionHandler, TransactionHandler.DeleteById, []handlerCase{
		{
			name:   "deletes_transaction",
			call:   calls("DeleteById", id, (*int64)(nil)).returning(nil),
			params: routeID(id),
			want:   http.StatusOK,
		},
		{name: "missing_id_returns_400", want: http.StatusBadRequest},
		{
			name:   "service_error_returns_500",
			call:   calls("DeleteById", id, mock.Anything).returning(assert.AnError),
			params: routeID(id),
			want:   http.StatusInternalServerError,
		},
	})
}

func TestTransactionHandler_IfMatch(t *testing.T) {
	id := uuid.New()
	patch := func(svc *mockTransactionService, ifMatch string) *httptest.ResponseRecorder {
		w, c := makeReq("PATCH", "/transactions/"+id.String(), model.Transaction{Amount: -200})
		c.Params = gin.Params{{Key: "id", Value: id.String()}}
		if ifMatch != "" {
			c.Request.Header.Set("If-Match", ifMatch)
		}
		newTransactionHandler(svc).Update(c)
		return w
	}

	t.Run("passes_the_version_and_returns_the_new_one", func(t *testing.T) {
		svc := &mockTransactionService{}
		svc.On("Update", mock.Anything, id, mock.Anything, mock.MatchedBy(func(v *int64) bool {
			return v != nil && *v == 7
		})).Return(int64(8), nil)
		w := patch(svc, `"7"`)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, `"8"`, w.Header().Get("ETag"))
		assert.Contains(t, w.Body.String(), `"version":8`)
	})
	t.Run("star_skips_the_check", func(t *testing.T) {
		svc := &mockTransactionService{}
		svc.On("Update", mock.Anything, id, mock.Anything, (*int64)(nil)).Return(int64(2), nil)
		assert.Equal(t, http.StatusOK, patch(svc, "*").Code)
	})
	for _, bad := range []string{`W/"7"`, `7`, `"7", "8"`, `"abc"`, `"0"`} {
		t.Run("rejects_"+bad, func(t *testing.T) {
			svc := &mockTransactionService{}
			assert.Equal(t, http.StatusBadRequest, patch(svc, bad).Code)
			svc.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		})
	}
	t.Run("stale_version_returns_412", func(t *testing.T) {
		svc := &mockTransactionService{}
		svc.On("Update", mock.Anything, id, mock.Anything, mock.Anything).
			Return(int64(0), errs.New(errs.CodeTransactionVersionConflict, "changed"))
		w := patch(svc, `"7"`)
		assert.Equal(t, http.StatusPreconditionFailed, w.Code)
		assert.Contains(t, w.Body.String(), string(errs.CodeTransactionVersionConflict))
	})
	t.Run("stale_delete_returns_412", func(t *testing.T) {
		svc := &mockTransactionService{}
		svc.On("DeleteById", mock.Anything, id, mock.Anything).
			Return(errs.New(errs.CodeTransactionVersionConflict, "changed"))
		w, c := makeReq("DELETE", "/transactions/"+id.String(), nil)
		c.Params = gin.Params{{Key: "id", Value: id.String()}}
		c.Request.Header.Set("If-Match", `"3"`)
		newTransactionHandler(svc).DeleteById(c)
		assert.Equal(t, http.StatusPreconditionFailed, w.Code)
	})
}
