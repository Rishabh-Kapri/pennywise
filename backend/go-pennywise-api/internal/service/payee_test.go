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

// budgetWithStartingPayee answers for any budget; uuid.Nil is one whose metadata has no such payee.
func budgetWithStartingPayee(payeeID uuid.UUID) *mockBudgetRepo {
	budgets := &mockBudgetRepo{}
	budgets.On("GetById", mock.Anything, mock.Anything).
		Return(&model.Budget{Metadata: model.BudgetMetadata{StartingBalPayeeID: payeeID}}, nil)
	return budgets
}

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
				return NewPayeeService(repo, budgetWithStartingPayee(uuid.New()), fakeDBTxn{}).GetAll(ctx)
			},
		},
		{
			method: "Search",
			args:   []any{budgetID, "ama"},
			answer: []model.Payee{{Name: "Amazon"}},
			call: func(ctx context.Context, repo *mockPayeeRepo) (any, error) {
				return NewPayeeService(repo, budgetWithStartingPayee(uuid.New()), fakeDBTxn{}).Search(ctx, "ama")
			},
		},
		{
			method: "GetById",
			args:   []any{budgetID, payeeID},
			answer: &model.Payee{ID: payeeID},
			call: func(ctx context.Context, repo *mockPayeeRepo) (any, error) {
				return NewPayeeService(repo, budgetWithStartingPayee(uuid.New()), fakeDBTxn{}).GetById(ctx, payeeID)
			},
		},
		{
			method: "GetStats",
			args:   []any{budgetID},
			answer: []model.PayeeStats{{RuleCount: 1}},
			call: func(ctx context.Context, repo *mockPayeeRepo) (any, error) {
				return NewPayeeService(repo, budgetWithStartingPayee(uuid.New()), fakeDBTxn{}).GetStats(ctx)
			},
		},
		{
			method: "Create",
			args:   []any{ofBudget},
			answer: &model.Payee{ID: payeeID, Name: "Walmart"},
			call: func(ctx context.Context, repo *mockPayeeRepo) (any, error) {
				return NewPayeeService(repo, budgetWithStartingPayee(uuid.New()), fakeDBTxn{}).Create(ctx, model.Payee{Name: "Walmart"})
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
		assert.NoError(t, NewPayeeService(repo, budgetWithStartingPayee(uuid.New()), fakeDBTxn{}).DeleteById(ctx, payeeID))
		repo.AssertExpectations(t)
	})

	t.Run("refuses_transfer_payee", func(t *testing.T) {
		payeeID, accountID := uuid.New(), uuid.New()
		repo := &mockPayeeRepo{}
		repo.On("GetById", mock.Anything, budgetID, payeeID).
			Return(&model.Payee{ID: payeeID, TransferAccountID: &accountID}, nil)
		err := NewPayeeService(repo, budgetWithStartingPayee(uuid.New()), fakeDBTxn{}).DeleteById(ctx, payeeID)
		assert.ErrorIs(t, err, ErrTransferPayee)
		repo.AssertNotCalled(t, "DeleteById", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("unknown_payee", func(t *testing.T) {
		payeeID := uuid.New()
		repo := &mockPayeeRepo{}
		repo.On("GetById", mock.Anything, budgetID, payeeID).Return(nil, repository.ErrNotFound)
		err := NewPayeeService(repo, budgetWithStartingPayee(uuid.New()), fakeDBTxn{}).DeleteById(ctx, payeeID)
		assert.ErrorIs(t, err, ErrPayeeNotFound)
	})
}

func TestPayeeService_MergeRejectsEmptySources(t *testing.T) {
	ctx := budgetCtxWith(uuid.New())
	svc := NewPayeeService(&mockPayeeRepo{}, budgetWithStartingPayee(uuid.New()), fakeDBTxn{})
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
	assert.NoError(t, NewPayeeService(repo, budgetWithStartingPayee(uuid.New()), fakeDBTxn{}).Update(ctx, payeeID, model.Payee{Name: "  Updated "}))
	repo.AssertExpectations(t)
}

func TestPayeeService_UpdateRefusesTransferPayee(t *testing.T) {
	budgetID, payeeID, accountID := uuid.New(), uuid.New(), uuid.New()
	repo := &mockPayeeRepo{}
	repo.On("GetById", mock.Anything, budgetID, payeeID).Return(&model.Payee{ID: payeeID, TransferAccountID: &accountID}, nil)
	err := NewPayeeService(repo, budgetWithStartingPayee(uuid.New()), fakeDBTxn{}).Update(budgetCtxWith(budgetID), payeeID, model.Payee{Name: "x"})
	assert.ErrorIs(t, err, ErrTransferPayee)
	repo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestPayeeService_StartingBalancePayee(t *testing.T) {
	startingID, otherID, budgetID := uuid.New(), uuid.New(), uuid.New()
	ctx := budgetCtxWith(budgetID)
	newRepo := func() *mockPayeeRepo {
		repo := &mockPayeeRepo{}
		for _, id := range []uuid.UUID{startingID, otherID} {
			repo.On("GetById", mock.Anything, budgetID, id).Return(&model.Payee{ID: id}, nil)
		}
		return repo
	}
	merge := func(targetID uuid.UUID, sourceIDs ...uuid.UUID) model.PayeeMergeRequest {
		return model.PayeeMergeRequest{TargetID: targetID, SourceIDs: sourceIDs}
	}

	// No write is mocked, so one that got through would panic.
	refused := map[string]func(PayeeService) error{
		"merge_source": func(s PayeeService) error {
			_, err := s.Merge(ctx, merge(otherID, startingID))
			return err
		},
		"merge_one_of_the_sources": func(s PayeeService) error {
			_, err := s.Merge(ctx, merge(otherID, uuid.New(), startingID))
			return err
		},
		"merge_target": func(s PayeeService) error {
			_, err := s.Merge(ctx, merge(startingID, otherID))
			return err
		},
		"delete": func(s PayeeService) error { return s.DeleteById(ctx, startingID) },
	}
	for name, call := range refused {
		t.Run("refuses_"+name, func(t *testing.T) {
			err := call(NewPayeeService(newRepo(), budgetWithStartingPayee(startingID), fakeDBTxn{}))
			assert.ErrorIs(t, err, ErrStartingBalancePayee)
		})
	}

	t.Run("can_be_renamed", func(t *testing.T) {
		repo := newRepo()
		repo.On("Update", mock.Anything, budgetID, startingID, model.Payee{Name: "Opening cash"}).Return(nil)
		svc := NewPayeeService(repo, budgetWithStartingPayee(startingID), fakeDBTxn{})
		assert.NoError(t, svc.Update(ctx, startingID, model.Payee{Name: "Opening cash"}))
	})

	t.Run("budget_without_one_still_merges", func(t *testing.T) {
		repo := newRepo()
		repo.On("Merge", mock.Anything, budgetID, otherID, []uuid.UUID{startingID}).
			Return(&model.PayeeMergeResult{TargetID: otherID, MergedPayees: 1}, nil)
		result, err := NewPayeeService(repo, budgetWithStartingPayee(uuid.Nil), fakeDBTxn{}).
			Merge(ctx, merge(otherID, startingID))
		assert.NoError(t, err)
		assert.Equal(t, 1, result.MergedPayees)
	})
}
