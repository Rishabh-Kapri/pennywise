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

type mockLoanMetadataService struct {
	mock.Mock
}

func (m *mockLoanMetadataService) GetAll(ctx context.Context) ([]model.LoanMetadata, error) {
	return result[[]model.LoanMetadata](m.Called(ctx))
}

func (m *mockLoanMetadataService) GetByAccountId(
	ctx context.Context,
	accountId uuid.UUID,
) (*model.LoanMetadata, error) {
	return result[*model.LoanMetadata](m.Called(ctx, accountId))
}

func (m *mockLoanMetadataService) Create(ctx context.Context, loan model.LoanMetadata) (*model.LoanMetadata, error) {
	return result[*model.LoanMetadata](m.Called(ctx, loan))
}

func (m *mockLoanMetadataService) Update(
	ctx context.Context,
	accountId uuid.UUID,
	loan model.LoanMetadata,
) (*model.LoanMetadata, error) {
	return result[*model.LoanMetadata](m.Called(ctx, accountId, loan))
}

func (m *mockLoanMetadataService) Delete(ctx context.Context, accountId uuid.UUID) error {
	return m.Called(ctx, accountId).Error(0)
}

func newLoanMetadataHandler(svc *mockLoanMetadataService) LoanMetadataHandler {
	return LoanMetadataHandler{Service: svc}
}

func accountParam(id string) gin.Params {
	return gin.Params{{Key: "accountId", Value: id}}
}

// loanTerms is what a client sends.
func loanTerms(accountID uuid.UUID) model.LoanMetadata {
	return model.LoanMetadata{
		AccountID:       accountID,
		InterestRate:    5.25,
		OriginalBalance: 25000,
		MonthlyPayment:  450,
		LoanStartDate:   "2024-01-15",
		CategoryID:      new(uuid.New()),
	}
}

func storedLoan(accountID uuid.UUID) *model.LoanMetadata {
	loan := loanTerms(accountID)
	loan.ID = uuid.New()
	return &loan
}

func TestLoanMetadataHandler_List(t *testing.T) {
	loan := storedLoan(uuid.New())
	runHandlerCases(t, newLoanMetadataHandler, LoanMetadataHandler.List, []handlerCase{
		{
			name: "returns_loans_successfully",
			call: calls("GetAll").returning([]model.LoanMetadata{*loan}, nil),
			want: http.StatusOK,
			json: []model.LoanMetadata{*loan},
		},
		{
			name: "returns_empty_list",
			call: calls("GetAll").returning([]model.LoanMetadata{}, nil),
			want: http.StatusOK,
		},
		{
			name: "service_error_returns_500",
			call: calls("GetAll").returning(nil, assert.AnError),
			want: http.StatusInternalServerError,
		},
	})
}

func TestLoanMetadataHandler_GetByAccountId(t *testing.T) {
	accountID := uuid.New()
	params := accountParam(accountID.String())
	runHandlerCases(t, newLoanMetadataHandler, LoanMetadataHandler.GetByAccountId, []handlerCase{
		{
			name:   "returns_loan_successfully",
			call:   calls("GetByAccountId", accountID).returning(storedLoan(accountID), nil),
			params: params,
			want:   http.StatusOK,
		},
		{name: "invalid_account_id_returns_400", params: accountParam("not-a-uuid"), want: http.StatusBadRequest},
		{
			name:   "not_found_returns_404",
			call:   calls("GetByAccountId", accountID).returning(nil, assert.AnError),
			params: params,
			want:   http.StatusNotFound,
		},
	})
}

func TestLoanMetadataHandler_Create(t *testing.T) {
	accountID := uuid.New()
	created := storedLoan(accountID)
	sameTerms := func(l model.LoanMetadata) bool { return l.AccountID == accountID && l.InterestRate == 5.25 }
	runHandlerCases(t, newLoanMetadataHandler, LoanMetadataHandler.Create, []handlerCase{
		{
			name: "creates_loan_successfully",
			call: calls("Create", mock.MatchedBy(sameTerms)).returning(created, nil),
			body: loanTerms(accountID),
			want: http.StatusCreated,
			json: created,
		},
		{name: "invalid_json_body_returns_400", body: "not json", want: http.StatusBadRequest},
		{
			name: "service_error_returns_500",
			call: calls("Create", mock.Anything).returning(nil, assert.AnError),
			body: loanTerms(accountID),
			want: http.StatusInternalServerError,
		},
	})
}

func TestLoanMetadataHandler_Update(t *testing.T) {
	accountID := uuid.New()
	stored := storedLoan(accountID)
	params := accountParam(accountID.String())
	newRate := func(l model.LoanMetadata) bool { return l.InterestRate == 4 }
	keepsUnsentFields := func(l model.LoanMetadata) bool {
		return l.InterestRate == 9.5 && l.MonthlyPayment == 0 && l.OriginalBalance == 30000 &&
			l.LoanStartDate == stored.LoanStartDate && l.CategoryID != nil && *l.CategoryID == *stored.CategoryID
	}
	// The handler reads the stored loan first, to decode the body onto it.
	withStoredLoan := func(svc *mockLoanMetadataService) LoanMetadataHandler {
		svc.On("GetByAccountId", mock.Anything, accountID).Return(stored, nil)
		return newLoanMetadataHandler(svc)
	}
	runHandlerCases(t, withStoredLoan, LoanMetadataHandler.Update, []handlerCase{
		{
			name:   "updates_loan_successfully",
			call:   calls("Update", accountID, mock.MatchedBy(newRate)).returning(stored, nil),
			params: params,
			body: model.LoanMetadata{
				InterestRate:    4,
				OriginalBalance: 20000,
				MonthlyPayment:  400,
				LoanStartDate:   "2024-06-01",
			},
			want: http.StatusOK,
		},
		{
			name:   "partial_body_keeps_unsent_fields",
			call:   calls("Update", accountID, mock.MatchedBy(keepsUnsentFields)).returning(stored, nil),
			params: params,
			body:   map[string]any{"interestRate": 9.5, "monthlyPayment": 0, "originalBalance": 30000},
			want:   http.StatusOK,
		},
		{name: "invalid_json_body_returns_400", params: params, body: "not json", want: http.StatusBadRequest},
		{
			name:   "service_error_returns_500",
			call:   calls("Update", accountID, mock.Anything).returning(nil, assert.AnError),
			params: params,
			body:   model.LoanMetadata{InterestRate: 4},
			want:   http.StatusInternalServerError,
		},
	})
	runHandlerCases(t, newLoanMetadataHandler, LoanMetadataHandler.Update, []handlerCase{
		{
			name:   "missing_loan_returns_404",
			call:   calls("GetByAccountId", accountID).returning(nil, assert.AnError),
			params: params,
			body:   map[string]any{"interestRate": 4.0},
			want:   http.StatusNotFound,
		},
		{
			name:   "invalid_account_id_returns_400",
			params: accountParam("not-a-uuid"),
			body:   model.LoanMetadata{InterestRate: 4},
			want:   http.StatusBadRequest,
		},
	})
}

func TestLoanMetadataHandler_Delete(t *testing.T) {
	accountID := uuid.New()
	params := accountParam(accountID.String())
	runHandlerCases(t, newLoanMetadataHandler, LoanMetadataHandler.Delete, []handlerCase{
		{
			name:   "deletes_loan_successfully",
			call:   calls("Delete", accountID).returning(nil),
			params: params,
			want:   http.StatusOK,
			json:   gin.H{"message": "loan metadata deleted"},
		},
		{name: "invalid_account_id_returns_400", params: accountParam("not-a-uuid"), want: http.StatusBadRequest},
		{
			name:   "service_error_returns_500",
			call:   calls("Delete", accountID).returning(assert.AnError),
			params: params,
			want:   http.StatusInternalServerError,
		},
	})
}
