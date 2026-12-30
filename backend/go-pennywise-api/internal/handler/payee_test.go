package handler

import (
	"context"
	"net/http"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type mockPayeeService struct{ mock.Mock }

func (m *mockPayeeService) GetAll(ctx context.Context) ([]model.Payee, error) {
	return result[[]model.Payee](m.Called(ctx))
}

func (m *mockPayeeService) Search(ctx context.Context, query string) ([]model.Payee, error) {
	return result[[]model.Payee](m.Called(ctx, query))
}

func (m *mockPayeeService) GetById(ctx context.Context, id uuid.UUID) (*model.Payee, error) {
	return result[*model.Payee](m.Called(ctx, id))
}

func (m *mockPayeeService) GetRules(ctx context.Context, id uuid.UUID) ([]model.PayeeRuleDetails, error) {
	return result[[]model.PayeeRuleDetails](m.Called(ctx, id))
}

func (m *mockPayeeService) CreateRule(ctx context.Context, id uuid.UUID, rule model.PayeeRule) error {
	return m.Called(ctx, id, rule).Error(0)
}

func (m *mockPayeeService) UpdateRule(ctx context.Context, id uuid.UUID, ruleId uuid.UUID, rule model.PayeeRule) error {
	return m.Called(ctx, id, ruleId, rule).Error(0)
}

func (m *mockPayeeService) DeleteRule(ctx context.Context, ruleId uuid.UUID) error {
	return m.Called(ctx, ruleId).Error(0)
}

func (m *mockPayeeService) Create(ctx context.Context, payee model.Payee) (*model.Payee, error) {
	return result[*model.Payee](m.Called(ctx, payee))
}

func (m *mockPayeeService) DeleteById(ctx context.Context, id uuid.UUID) error {
	return m.Called(ctx, id).Error(0)
}

func (m *mockPayeeService) Update(ctx context.Context, id uuid.UUID, payee model.Payee) error {
	return m.Called(ctx, id, payee).Error(0)
}

func (m *mockPayeeService) GetStats(ctx context.Context) ([]model.PayeeStats, error) {
	return result[[]model.PayeeStats](m.Called(ctx))
}

func (m *mockPayeeService) GetAllRules(ctx context.Context) ([]model.PayeeRuleDetails, error) {
	return result[[]model.PayeeRuleDetails](m.Called(ctx))
}

func (m *mockPayeeService) Merge(ctx context.Context, req model.PayeeMergeRequest) (*model.PayeeMergeResult, error) {
	return result[*model.PayeeMergeResult](m.Called(ctx, req))
}

func newPayeeHandler(svc *mockPayeeService) PayeeHandler {
	return PayeeHandler{Service: svc}
}

func newPayeeRuleHandler(svc *mockPayeeService) PayeeRuleHandler {
	return PayeeRuleHandler{Service: svc}
}

func TestPayeeHandler_Merge(t *testing.T) {
	target, source := uuid.New(), uuid.New()
	body := model.PayeeMergeRequest{TargetID: target, SourceIDs: []uuid.UUID{source}}
	runHandlerCases(t, newPayeeHandler, PayeeHandler.Merge, []handlerCase{
		{
			name: "returns_result",
			call: calls("Merge", body).returning(&model.PayeeMergeResult{TargetID: target, Transactions: 3}, nil),
			body: body,
			want: http.StatusOK,
			has:  `"transactions":3`,
		},
		{name: "missing_sources_returns_400", body: gin.H{"targetId": target}, want: http.StatusBadRequest},
		{
			name: "transfer_payee_returns_400",
			call: calls("Merge", body).returning(nil, service.ErrTransferPayee),
			body: body,
			want: http.StatusBadRequest,
		},
		{
			name: "starting_balance_payee_returns_400",
			call: calls("Merge", body).returning(nil, service.ErrStartingBalancePayee),
			body: body,
			want: http.StatusBadRequest,
			has:  "starting balance payee",
		},
		{
			name: "unknown_payee_returns_404",
			call: calls("Merge", body).returning(nil, service.ErrPayeeNotFound),
			body: body,
			want: http.StatusNotFound,
		},
	})
}

func TestPayeeHandler_StatsAndRules(t *testing.T) {
	svc := &mockPayeeService{}
	svc.On("GetStats", mock.Anything).Return([]model.PayeeStats{{TransactionCount: 2}}, nil)
	svc.On("GetAllRules", mock.Anything).Return([]model.PayeeRuleDetails{{MatchString: "AMZN"}}, nil)

	w, c := makeReq("GET", "/payees/stats", nil)
	PayeeHandler{Service: svc}.Stats(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"transactionCount":2`)

	w, c = makeReq("GET", "/payees/rules", nil)
	PayeeRuleHandler{Service: svc}.ListRules(c)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "AMZN")
}

func TestPayeeHandler_List(t *testing.T) {
	runHandlerCases(t, newPayeeHandler, PayeeHandler.List, []handlerCase{
		{
			name: "returns_payees",
			call: calls("GetAll").returning([]model.Payee{{Name: "Amazon"}}, nil),
			want: http.StatusOK,
		},
		{
			name: "service_error_returns_500",
			call: calls("GetAll").returning(nil, assert.AnError),
			want: http.StatusInternalServerError,
		},
	})
}

func TestPayeeHandler_GetById(t *testing.T) {
	id := uuid.New()
	runHandlerCases(t, newPayeeHandler, PayeeHandler.GetById, []handlerCase{
		{
			name:   "returns_payee",
			call:   calls("GetById", id).returning(&model.Payee{ID: id, Name: "Amazon"}, nil),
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

func TestPayeeHandler_GetRules(t *testing.T) {
	id := uuid.New()
	runHandlerCases(t, newPayeeRuleHandler, PayeeRuleHandler.GetRules, []handlerCase{
		{
			name:   "returns_rules",
			call:   calls("GetRules", id).returning([]model.PayeeRuleDetails{}, nil),
			params: routeID(id),
			want:   http.StatusOK,
		},
		{
			name:   "service_error_returns_500",
			call:   calls("GetRules", id).returning(nil, assert.AnError),
			params: routeID(id),
			want:   http.StatusInternalServerError,
		},
	})
}

func TestPayeeHandler_CreateRule(t *testing.T) {
	id := uuid.New()
	runHandlerCases(t, newPayeeRuleHandler, PayeeRuleHandler.CreateRule, []handlerCase{
		{
			name:   "creates_rule",
			call:   calls("CreateRule", id, mock.Anything).returning(nil),
			params: routeID(id),
			body:   model.PayeeRule{MatchString: "amazon"},
			want:   http.StatusCreated,
		},
		{
			name:   "service_error_returns_400",
			call:   calls("CreateRule", id, mock.Anything).returning(assert.AnError),
			params: routeID(id),
			body:   model.PayeeRule{MatchString: "x"},
			want:   http.StatusBadRequest,
		},
		{name: "bind_error_returns_400", params: routeID(id), body: "not-json", want: http.StatusBadRequest},
	})
}

func TestPayeeHandler_UpdateRule(t *testing.T) {
	id := uuid.New()
	ruleId := uuid.New()
	runHandlerCases(t, newPayeeRuleHandler, PayeeRuleHandler.UpdateRule, []handlerCase{
		{
			name:   "updates_rule",
			call:   calls("UpdateRule", id, ruleId, mock.Anything).returning(nil),
			params: gin.Params{{Key: "id", Value: id.String()}, {Key: "ruleId", Value: ruleId.String()}},
			body:   model.PayeeRule{MatchString: "new"},
			want:   http.StatusOK,
		},
		{
			name:   "missing_id_returns_400",
			params: gin.Params{{Key: "ruleId", Value: ruleId.String()}},
			body:   model.PayeeRule{},
			want:   http.StatusBadRequest,
		},
		{
			name:   "missing_ruleId_returns_400",
			params: routeID(id),
			body:   model.PayeeRule{},
			want:   http.StatusBadRequest,
		},
		{
			name:   "bind_error_returns_400",
			params: gin.Params{{Key: "id", Value: id.String()}, {Key: "ruleId", Value: ruleId.String()}},
			body:   "not-json",
			want:   http.StatusBadRequest,
		},
		{
			name:   "missing_rule_returns_404",
			call:   calls("UpdateRule", id, ruleId, mock.Anything).returning(repository.ErrNotFound),
			params: gin.Params{{Key: "id", Value: id.String()}, {Key: "ruleId", Value: ruleId.String()}},
			body:   model.PayeeRule{MatchString: "x"},
			want:   http.StatusNotFound,
			has:    "deleted or moved",
		},
		{
			name:   "string_of_another_rule_returns_409",
			call:   calls("UpdateRule", id, ruleId, mock.Anything).returning(repository.ErrDuplicate),
			params: gin.Params{{Key: "id", Value: id.String()}, {Key: "ruleId", Value: ruleId.String()}},
			body:   model.PayeeRule{MatchString: "test"},
			want:   http.StatusConflict,
			has:    "Another rule already uses this bank string",
		},
		{
			name:   "service_error_returns_500",
			call:   calls("UpdateRule", id, ruleId, mock.Anything).returning(assert.AnError),
			params: gin.Params{{Key: "id", Value: id.String()}, {Key: "ruleId", Value: ruleId.String()}},
			body:   model.PayeeRule{MatchString: "x"},
			want:   http.StatusInternalServerError,
		},
	})
}

func TestPayeeHandler_DeleteRule(t *testing.T) {
	ruleId := uuid.New()
	runHandlerCases(t, newPayeeRuleHandler, PayeeRuleHandler.DeleteRule, []handlerCase{
		{
			name:   "deletes_rule",
			call:   calls("DeleteRule", ruleId).returning(nil),
			params: gin.Params{{Key: "ruleId", Value: ruleId.String()}},
			want:   http.StatusOK,
		},
		{name: "missing_rule_id_returns_400", want: http.StatusBadRequest},
		{
			name:   "service_error_returns_500",
			call:   calls("DeleteRule", ruleId).returning(assert.AnError),
			params: gin.Params{{Key: "ruleId", Value: ruleId.String()}},
			want:   http.StatusInternalServerError,
		},
	})
}

func TestPayeeHandler_Update(t *testing.T) {
	id := uuid.New()
	runHandlerCases(t, newPayeeHandler, PayeeHandler.Update, []handlerCase{
		{
			name:   "updates_payee",
			call:   calls("Update", id, mock.Anything).returning(nil),
			params: routeID(id),
			body:   model.Payee{Name: "Updated"},
			want:   http.StatusOK,
		},
		{
			name:   "service_error_returns_500",
			call:   calls("Update", id, mock.Anything).returning(assert.AnError),
			params: routeID(id),
			body:   model.Payee{Name: "X"},
			want:   http.StatusInternalServerError,
		},
		{name: "missing_id_returns_400", body: model.Payee{}, want: http.StatusBadRequest},
		{name: "bind_error_returns_400", params: routeID(id), body: "not-json", want: http.StatusBadRequest},
	})
}

func TestPayeeHandler_DeleteById(t *testing.T) {
	id := uuid.New()
	runHandlerCases(t, newPayeeHandler, PayeeHandler.DeleteById, []handlerCase{
		{
			name:   "deletes_payee",
			call:   calls("DeleteById", id).returning(nil),
			params: routeID(id),
			want:   http.StatusOK,
		},
		{
			name:   "service_error_returns_500",
			call:   calls("DeleteById", id).returning(assert.AnError),
			params: routeID(id),
			want:   http.StatusInternalServerError,
		},
		{name: "missing_id", want: http.StatusBadRequest},
	})
}

func TestPayeeHandler_Search(t *testing.T) {
	runHandlerCases(t, newPayeeHandler, PayeeHandler.Search, []handlerCase{
		{
			name:  "returns_payees",
			call:  calls("Search", "ama").returning([]model.Payee{{Name: "Amazon"}}, nil),
			query: "name=ama",
			want:  http.StatusOK,
		},
		{
			name:  "service_error_returns_500",
			call:  calls("Search", "bad").returning(nil, assert.AnError),
			query: "name=bad",
			want:  http.StatusInternalServerError,
		},
	})
}

func TestPayeeHandler_Create(t *testing.T) {
	runHandlerCases(t, newPayeeHandler, PayeeHandler.Create, []handlerCase{
		{
			name: "creates_payee",
			call: calls("Create", mock.Anything).returning(&model.Payee{ID: uuid.New(), Name: "Walmart"}, nil),
			body: model.Payee{Name: "Walmart"},
			want: http.StatusCreated,
		},
		{name: "invalid_json_returns_500", body: "not-json", want: http.StatusInternalServerError},
		{
			name: "service_error_returns_400",
			call: calls("Create", mock.Anything).returning(nil, assert.AnError),
			body: model.Payee{Name: "X"},
			want: http.StatusBadRequest,
		},
	})
}
