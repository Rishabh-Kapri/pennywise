package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestPayeeService(t *testing.T) {
	budgetID, payeeID := uuid.New(), uuid.New()
	ctx := budgetCtxWith(budgetID)
	ofBudget := mock.MatchedBy(func(p model.Payee) bool { return p.Name == "Walmart" && p.BudgetID == budgetID })
	runRepoCalls(t, ctx, []repoCall[*mockPayeeRepo]{
		{
			method: "GetAll",
			args:   []any{budgetID},
			answer: []model.Payee{{ID: payeeID, Name: "Amazon"}},
			call: func(ctx context.Context, repo *mockPayeeRepo) (any, error) {
				return NewPayeeService(repo, fakeDBTxn{}).GetAll(ctx)
			},
		},
		{
			method: "Search",
			args:   []any{budgetID, "ama"},
			answer: []model.Payee{{Name: "Amazon"}},
			call: func(ctx context.Context, repo *mockPayeeRepo) (any, error) {
				return NewPayeeService(repo, fakeDBTxn{}).Search(ctx, "ama")
			},
		},
		{
			method: "GetById",
			args:   []any{budgetID, payeeID},
			answer: &model.Payee{ID: payeeID},
			call: func(ctx context.Context, repo *mockPayeeRepo) (any, error) {
				return NewPayeeService(repo, fakeDBTxn{}).GetById(ctx, payeeID)
			},
		},
		{
			method: "GetStats",
			args:   []any{budgetID},
			answer: []model.PayeeStats{{RuleCount: 1}},
			call: func(ctx context.Context, repo *mockPayeeRepo) (any, error) {
				return NewPayeeService(repo, fakeDBTxn{}).GetStats(ctx)
			},
		},
		{
			method: "Create",
			args:   []any{ofBudget},
			answer: &model.Payee{ID: payeeID, Name: "Walmart"},
			call: func(ctx context.Context, repo *mockPayeeRepo) (any, error) {
				return NewPayeeService(repo, fakeDBTxn{}).Create(ctx, model.Payee{Name: "Walmart"})
			},
		},
	})
}

func TestPayeeService_DeleteById(t *testing.T) {
	budgetID := uuid.New()
	ctx := budgetCtxWith(budgetID)

	t.Run("deletes_payee", func(t *testing.T) {
		payeeID := uuid.New()
		repo := &mockPayeeRepo{}
		repo.On("GetById", mock.Anything, budgetID, payeeID).Return(&model.Payee{ID: payeeID}, nil)
		repo.On("DeleteById", mock.Anything, budgetID, payeeID).Return(nil)
		assert.NoError(t, NewPayeeService(repo, fakeDBTxn{}).DeleteById(ctx, payeeID))
		repo.AssertExpectations(t)
	})

	t.Run("refuses_transfer_payee", func(t *testing.T) {
		payeeID, accountID := uuid.New(), uuid.New()
		repo := &mockPayeeRepo{}
		repo.On("GetById", mock.Anything, budgetID, payeeID).
			Return(&model.Payee{ID: payeeID, TransferAccountID: &accountID}, nil)
		err := NewPayeeService(repo, fakeDBTxn{}).DeleteById(ctx, payeeID)
		assert.ErrorIs(t, err, ErrTransferPayee)
		repo.AssertNotCalled(t, "DeleteById", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("unknown_payee", func(t *testing.T) {
		payeeID := uuid.New()
		repo := &mockPayeeRepo{}
		repo.On("GetById", mock.Anything, budgetID, payeeID).Return(nil, repository.ErrNotFound)
		err := NewPayeeService(repo, fakeDBTxn{}).DeleteById(ctx, payeeID)
		assert.ErrorIs(t, err, ErrPayeeNotFound)
	})
}

func TestPayeeService_MergeRejectsEmptySources(t *testing.T) {
	ctx := budgetCtxWith(uuid.New())
	svc := NewPayeeService(&mockPayeeRepo{}, fakeDBTxn{})
	target := uuid.New()

	// the target as its own source, and nil ids, leave nothing to merge
	for _, sources := range [][]uuid.UUID{nil, {target}, {uuid.Nil, target}} {
		_, err := svc.Merge(ctx, model.PayeeMergeRequest{TargetID: target, SourceIDs: sources})
		assert.ErrorIs(t, err, ErrInvalidPayeeMerge)
	}
	_, err := svc.Merge(ctx, model.PayeeMergeRequest{SourceIDs: []uuid.UUID{uuid.New()}})
	assert.ErrorIs(t, err, ErrInvalidPayeeMerge)
}

func TestPayeeService_Update(t *testing.T) {
	budgetID := uuid.New()
	payeeID := uuid.New()
	ctx := budgetCtxWith(budgetID)
	repo := &mockPayeeRepo{}
	repo.On("GetById", mock.Anything, budgetID, payeeID).Return(&model.Payee{ID: payeeID}, nil)
	repo.On("Update", mock.Anything, budgetID, payeeID, model.Payee{Name: "Updated"}).Return(nil)
	assert.NoError(t, NewPayeeService(repo, fakeDBTxn{}).Update(ctx, payeeID, model.Payee{Name: "  Updated "}))
	repo.AssertExpectations(t)
}

func TestPayeeService_UpdateRefusesTransferPayee(t *testing.T) {
	budgetID, payeeID, accountID := uuid.New(), uuid.New(), uuid.New()
	repo := &mockPayeeRepo{}
	repo.On("GetById", mock.Anything, budgetID, payeeID).Return(&model.Payee{ID: payeeID, TransferAccountID: &accountID}, nil)
	err := NewPayeeService(repo, fakeDBTxn{}).Update(budgetCtxWith(budgetID), payeeID, model.Payee{Name: "x"})
	assert.ErrorIs(t, err, ErrTransferPayee)
	repo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}
