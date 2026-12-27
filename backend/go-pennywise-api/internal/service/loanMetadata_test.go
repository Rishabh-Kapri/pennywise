package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
)

func TestLoanMetadataService(t *testing.T) {
	budgetID, accountID := uuid.New(), uuid.New()
	ctx := budgetCtxWith(budgetID)
	terms := model.LoanMetadata{
		AccountID:       accountID,
		InterestRate:    6.5,
		OriginalBalance: 30000,
		MonthlyPayment:  500,
		LoanStartDate:   "2024-03-01",
		CategoryID:      new(uuid.New()),
	}
	loan := terms
	loan.ID = uuid.New()
	runRepoCalls(t, ctx, []repoCall[*mockLoanMetadataRepo]{
		{
			method: "GetAllByBudgetId",
			args:   []any{budgetID},
			answer: []model.LoanMetadata{loan, {ID: uuid.New()}},
			call: func(ctx context.Context, repo *mockLoanMetadataRepo) (any, error) {
				return NewLoanMetadataService(repo).GetAll(ctx)
			},
		},
		{
			method: "GetAllByBudgetId",
			args:   []any{budgetID},
			answer: []model.LoanMetadata{},
			call: func(ctx context.Context, repo *mockLoanMetadataRepo) (any, error) {
				return NewLoanMetadataService(repo).GetAll(ctx)
			},
		},
		{
			method: "GetByAccountId",
			args:   []any{accountID},
			answer: &loan,
			call: func(ctx context.Context, repo *mockLoanMetadataRepo) (any, error) {
				return NewLoanMetadataService(repo).GetByAccountId(ctx, accountID)
			},
		},
		{
			method: "Create",
			args:   []any{terms},
			answer: &loan,
			call: func(ctx context.Context, repo *mockLoanMetadataRepo) (any, error) {
				return NewLoanMetadataService(repo).Create(ctx, terms)
			},
		},
		{
			method: "Update",
			args:   []any{accountID, terms},
			answer: &loan,
			call: func(ctx context.Context, repo *mockLoanMetadataRepo) (any, error) {
				return NewLoanMetadataService(repo).Update(ctx, accountID, terms)
			},
		},
		{
			method: "Delete",
			args:   []any{accountID},
			call: func(ctx context.Context, repo *mockLoanMetadataRepo) (any, error) {
				return nil, NewLoanMetadataService(repo).Delete(ctx, accountID)
			},
		},
	})
}
