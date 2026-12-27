package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
)

func TestTransactionQueries(t *testing.T) {
	budgetID := uuid.New()
	ctx := budgetCtxWith(budgetID)
	filter := &model.TransactionFilter{AccountIDs: []uuid.UUID{uuid.New()}}
	runRepoCalls(t, ctx, []repoCall[*mockTransactionRepo]{
		{
			method: "GetAll",
			args:   []any{budgetID, mock.Anything},
			answer: []model.Transaction{{ID: uuid.New()}},
			call: func(ctx context.Context, repo *mockTransactionRepo) (any, error) {
				return NewTransactions(TransactionDeps{Transactions: repo}).Queries.GetAll(ctx)
			},
		},
		{
			method: "GetAllNormalized",
			args:   []any{budgetID, filter},
			answer: model.PaginatedResponse[model.Transaction]{Data: []model.Transaction{{ID: uuid.New()}}},
			call: func(ctx context.Context, repo *mockTransactionRepo) (any, error) {
				return NewTransactions(TransactionDeps{Transactions: repo}).Queries.GetAllNormalized(ctx, filter)
			},
		},
	})
}
