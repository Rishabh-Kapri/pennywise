package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func newCategoryService(repo *mockCategoryRepo) CategoryService {
	return NewCategoryService(repo, nil, nil, nil, fakeDBTxn{})
}

func TestCategoryService(t *testing.T) {
	budgetID, catID := uuid.New(), uuid.New()
	ctx := budgetCtxWith(budgetID)
	ofBudget := mock.MatchedBy(func(c model.Category) bool { return c.Name == "Groceries" && c.BudgetID == budgetID })
	runRepoCalls(t, ctx, []repoCall[*mockCategoryRepo]{
		{
			method: "GetAll",
			args:   []any{budgetID},
			answer: []model.Category{{ID: catID}},
			call: func(ctx context.Context, repo *mockCategoryRepo) (any, error) {
				return newCategoryService(repo).GetAll(ctx)
			},
		},
		{
			method: "Search",
			args:   []any{budgetID, "gro"},
			answer: []model.Category{{Name: "Groceries"}},
			call: func(ctx context.Context, repo *mockCategoryRepo) (any, error) {
				return newCategoryService(repo).Search(ctx, "gro")
			},
		},
		{
			method: "GetById",
			args:   []any{budgetID, catID},
			answer: &model.Category{ID: catID},
			call: func(ctx context.Context, repo *mockCategoryRepo) (any, error) {
				return newCategoryService(repo).GetById(ctx, catID)
			},
		},
		{
			method: "GetInflowBalance",
			args:   []any{budgetID},
			answer: 100.5,
			call: func(ctx context.Context, repo *mockCategoryRepo) (any, error) {
				return newCategoryService(repo).GetInflowBalance(ctx)
			},
		},
		{
			method: "Create",
			args:   []any{ofBudget},
			answer: &model.Category{ID: catID, Name: "Groceries"},
			call: func(ctx context.Context, repo *mockCategoryRepo) (any, error) {
				return newCategoryService(repo).Create(ctx, model.Category{Name: "Groceries"})
			},
		},
		{
			method: "Update",
			args:   []any{budgetID, catID, mock.Anything},
			call: func(ctx context.Context, repo *mockCategoryRepo) (any, error) {
				return nil, newCategoryService(repo).Update(ctx, catID, model.Category{Name: "Updated"})
			},
		},
		{
			method: "DeleteById",
			args:   []any{budgetID, catID},
			call: func(ctx context.Context, repo *mockCategoryRepo) (any, error) {
				return nil, newCategoryService(repo).DeleteById(ctx, catID)
			},
		},
	})
}

func TestCategoryService_UpdateDetails(t *testing.T) {
	budgetID := uuid.New()
	catID := uuid.New()
	ctx := budgetCtxWith(budgetID)
	desc := "Supermarket runs"

	t.Run("updates_description_only", func(t *testing.T) {
		repo := &mockCategoryRepo{}
		repo.On("UpdateDetails", mock.Anything, budgetID, catID, (*string)(nil), &desc).Return(nil)
		err := newCategoryService(repo).
			UpdateDetails(ctx, catID, model.CategoryDetailsUpdate{Description: &desc})
		assert.NoError(t, err)
		repo.AssertExpectations(t)
	})

	t.Run("missing_category_is_not_found", func(t *testing.T) {
		repo := &mockCategoryRepo{}
		repo.On("UpdateDetails", mock.Anything, budgetID, catID, (*string)(nil), &desc).Return(repository.ErrNotFound)
		err := newCategoryService(repo).
			UpdateDetails(ctx, catID, model.CategoryDetailsUpdate{Description: &desc})
		assert.ErrorIs(t, err, ErrCategoryNotFound)
	})
}

func TestCategoryService_SuggestDescription(t *testing.T) {
	budgetID := uuid.New()
	catID := uuid.New()
	ctx := budgetCtxWith(budgetID)
	descCtx := &model.CategoryDescriptionContext{
		CategoryName:      "Groceries",
		GroupName:         "Food",
		SiblingCategories: []string{"Dining Out"},
		TopPayees:         []string{"BigBasket"},
	}

	t.Run("returns_cipher_suggestion", func(t *testing.T) {
		repo := &mockCategoryRepo{}
		repo.On("GetDescriptionContext", mock.Anything, budgetID, catID, descriptionPayeeLimit).Return(descCtx, nil)
		cipher := &mockCipherClient{}
		cipher.On("SuggestCategoryDescription", mock.Anything, *descCtx).
			Return(&CategoryDescriptionResponse{Description: "Food and household staples."}, nil)

		got, err := NewCategoryService(repo, nil, nil, cipher, fakeDBTxn{}).SuggestDescription(ctx, catID)
		assert.NoError(t, err)
		assert.Equal(t, "Food and household staples.", got)
		repo.AssertExpectations(t)
		cipher.AssertExpectations(t)
	})

	t.Run("missing_category_is_not_found", func(t *testing.T) {
		repo := &mockCategoryRepo{}
		repo.On("GetDescriptionContext", mock.Anything, budgetID, catID, descriptionPayeeLimit).Return(nil, repository.ErrNotFound)
		_, err := NewCategoryService(repo, nil, nil, &mockCipherClient{}, fakeDBTxn{}).SuggestDescription(ctx, catID)
		assert.ErrorIs(t, err, ErrCategoryNotFound)
	})

	t.Run("cipher_failure_is_unavailable", func(t *testing.T) {
		repo := &mockCategoryRepo{}
		repo.On("GetDescriptionContext", mock.Anything, budgetID, catID, descriptionPayeeLimit).Return(descCtx, nil)
		cipher := &mockCipherClient{}
		cipher.On("SuggestCategoryDescription", mock.Anything, *descCtx).Return(nil, errors.New("all providers failed"))
		_, err := NewCategoryService(repo, nil, nil, cipher, fakeDBTxn{}).SuggestDescription(ctx, catID)
		assert.ErrorIs(t, err, ErrDescriptionUnavailable)
	})
}

func TestCategoryService_UpdateMonthlyBudget(t *testing.T) {
	budgetID, categoryID := uuid.New(), uuid.New()
	ctx := budgetCtxWith(budgetID)

	t.Run("sets the amount for a live category", func(t *testing.T) {
		cats, mb := &mockCategoryRepo{}, &mockMonthlyBudgetRepo{}
		cats.On("GetByIdSimplified", mock.Anything, budgetID, categoryID).Return(&model.Category{ID: categoryID}, nil).Once()
		mb.On("SetBudgeted", mock.Anything, budgetID, categoryID, "2026-10", 250.0).Return(nil).Once()
		require.NoError(t, NewCategoryService(cats, mb, nil, nil, fakeDBTxn{}).UpdateMonthlyBudget(ctx, categoryID, 250, "2026-10"))
		mb.AssertExpectations(t)
	})
	t.Run("refuses a malformed month", func(t *testing.T) {
		cats, mb := &mockCategoryRepo{}, &mockMonthlyBudgetRepo{}
		for _, month := range []string{"2026-13", "2026-1", "2026-10-01", ""} {
			assert.ErrorIs(t, NewCategoryService(cats, mb, nil, nil, fakeDBTxn{}).UpdateMonthlyBudget(ctx, categoryID, 1, month), ErrInvalidMonth)
		}
		mb.AssertNotCalled(t, "SetBudgeted", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})
	t.Run("refuses a category of another budget or a deleted one", func(t *testing.T) {
		cats, mb := &mockCategoryRepo{}, &mockMonthlyBudgetRepo{}
		cats.On("GetByIdSimplified", mock.Anything, budgetID, categoryID).Return(nil, repository.ErrNotFound).Once()
		assert.ErrorIs(t, NewCategoryService(cats, mb, nil, nil, fakeDBTxn{}).UpdateMonthlyBudget(ctx, categoryID, 1, "2026-10"), repository.ErrNotFound)
		mb.AssertNotCalled(t, "SetBudgeted", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})
	t.Run("refuses Ready to Assign itself", func(t *testing.T) {
		cats, mb := &mockCategoryRepo{}, &mockMonthlyBudgetRepo{}
		cats.On("GetByIdSimplified", mock.Anything, budgetID, categoryID).Return(&model.Category{ID: categoryID, IsSystem: true}, nil).Once()
		assert.ErrorIs(t, NewCategoryService(cats, mb, nil, nil, fakeDBTxn{}).UpdateMonthlyBudget(ctx, categoryID, 1, "2026-10"), ErrCategoryNotBudgetable)
	})
}
