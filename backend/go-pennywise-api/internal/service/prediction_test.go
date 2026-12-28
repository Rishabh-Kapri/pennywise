package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestPredictionService(t *testing.T) {
	budgetID, txnID := uuid.New(), uuid.New()
	ctx := budgetCtxWith(budgetID)
	ofBudget := mock.MatchedBy(func(p model.Prediction) bool { return p.BudgetID == budgetID })
	runRepoCalls(t, ctx, []repoCall[*mockPredictionRepo]{
		{
			method: "GetAll",
			args:   []any{budgetID},
			answer: []model.Prediction{{ID: uuid.New()}},
			call: func(ctx context.Context, repo *mockPredictionRepo) (any, error) {
				return NewPredictionService(repo, &mockCipherPredictionRepo{}).GetAll(ctx)
			},
		},
		{
			method: "Create",
			args:   []any{ofBudget},
			answer: []model.Prediction{{ID: uuid.New()}},
			call: func(ctx context.Context, repo *mockPredictionRepo) (any, error) {
				return NewPredictionService(repo, &mockCipherPredictionRepo{}).Create(ctx, model.Prediction{})
			},
		},
		{
			method: "DeleteByTxnId",
			args:   []any{budgetID, txnID},
			call: func(ctx context.Context, repo *mockPredictionRepo) (any, error) {
				return nil, NewPredictionService(repo, &mockCipherPredictionRepo{}).DeleteById(ctx, txnID)
			},
		},
	})
}

func TestPredictionService_CreateCipherPrediction(t *testing.T) {
	budgetID := uuid.New()
	ctx := budgetCtxWith(budgetID)
	ofBudget := mock.MatchedBy(func(p model.CipherPredictionRecord) bool { return p.BudgetID == budgetID })
	runRepoCalls(t, ctx, []repoCall[*mockCipherPredictionRepo]{
		{
			method: "Create",
			args:   []any{ofBudget},
			answer: &model.CipherPredictionRecord{BudgetID: budgetID},
			call: func(ctx context.Context, repo *mockCipherPredictionRepo) (any, error) {
				return NewPredictionService(&mockPredictionRepo{}, repo).CreateCipherPrediction(ctx, model.CipherPredictionRecord{})
			},
		},
	})
}

// Update has no body yet.
func TestPredictionService_Update(t *testing.T) {
	svc := NewPredictionService(&mockPredictionRepo{}, &mockCipherPredictionRepo{})
	assert.NoError(t, svc.Update(budgetCtxWith(uuid.New()), uuid.New(), model.Prediction{}))
}
