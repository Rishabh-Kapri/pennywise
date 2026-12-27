package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

type savedLoanTerms struct {
	LoanMetadataService
	terms model.LoanMetadata
}

func (s savedLoanTerms) GetByAccountId(_ context.Context, id uuid.UUID) (*model.LoanMetadata, error) {
	if id != s.terms.AccountID {
		return nil, errors.New("unexpected account")
	}
	return &s.terms, nil
}

// A previous commit succeeded but its response did not reach the device.
func TestLoanRetryRequiresTheSameBudgetDraftAndTerms(t *testing.T) {
	budget := uuid.New()
	ctx := utils.WithBudgetID(t.Context(), budget)
	day := "2026-02-01"
	req := NewLoan{
		RequestID: uuid.NewString(), Type: "loan", Name: "Car",
		Metadata: model.LoanMetadata{LoanStartDate: "2026-01-01", FirstPaymentDate: &day, MonthlyPayment: 1000, OriginalBalance: 20000, InterestRate: 5},
	}
	id := uuid.NewSHA1(budget, []byte("loan:"+req.RequestID))
	terms := req.Metadata
	terms.AccountID = id
	saved := &model.Account{ID: id, BudgetID: budget, Name: req.Name, Type: req.Type}
	accounts := new(mockAccountRepo)
	accounts.On("Create", mock.Anything, mock.MatchedBy(func(a model.Account) bool {
		return a.ID == id && a.BudgetID == budget
	})).Return(nil, errors.New("duplicate account")).Twice()
	accounts.On("GetById", mock.Anything, budget, id).Return(saved, nil).Twice()
	s := LoanAccounts{Accounts: accounts, Tx: fakeDBTxn{}, Metadata: savedLoanTerms{terms: terms}}
	replayed, err := s.Create(ctx, req)
	require.NoError(t, err)
	require.Equal(t, id, replayed.Account.ID)
	req.Metadata.OriginalBalance++
	_, err = s.Create(ctx, req)
	require.ErrorIs(t, err, ErrLoanAlreadySaved)
	accounts.AssertExpectations(t)
}
