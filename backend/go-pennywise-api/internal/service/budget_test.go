package service

import (
	"context"
	"net/http"
	"testing"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func newBudgetService(repo *mockBudgetRepo, members *mockBudgetMemberRepo) BudgetService {
	return NewBudgetService(
		repo, members, &mockPayeeRepo{}, &mockCategoryRepo{}, &mockCategoryGroupRepo{}, fakeDBTxn{},
	)
}

func TestBudgetService_GetAll(t *testing.T) {
	ctx, userID := context.Background(), uuid.New()
	runRepoCalls(t, ctx, []repoCall[*mockBudgetRepo]{
		{
			method: "GetAll",
			args:   []any{userID},
			answer: []model.Budget{{ID: uuid.New(), Name: "Main"}},
			call: func(ctx context.Context, repo *mockBudgetRepo) (any, error) {
				return newBudgetService(repo, &mockBudgetMemberRepo{}).GetAll(ctx, userID)
			},
		},
	})
}

func TestBudgetService_CreateErrors(t *testing.T) {
	ctx, userID := context.Background(), uuid.New()
	repo := &mockBudgetRepo{}
	svc := newBudgetService(repo, &mockBudgetMemberRepo{})

	budget, err := svc.Create(ctx, model.CreateBudgetRequest{Name: "   "}, userID)
	assert.Error(t, err, "a blank name")
	assert.Nil(t, budget)

	repo.On("Create", mock.Anything, "Budget", userID).Return(nil, assert.AnError)
	budget, err = svc.Create(ctx, model.CreateBudgetRequest{Name: "Budget"}, userID)
	assert.Error(t, err)
	assert.Nil(t, budget)
	repo.AssertExpectations(t)
}

func TestBudgetService_Update(t *testing.T) {
	ctx := context.Background()
	budgetID, userID := uuid.New(), uuid.New()

	t.Run("owner_renames", func(t *testing.T) {
		repo, members := &mockBudgetRepo{}, &mockBudgetMemberRepo{}
		members.On("Role", mock.Anything, budgetID, userID).Return(model.BudgetRoleOwner, nil)
		repo.On("GetById", mock.Anything, budgetID).Return(&model.Budget{ID: budgetID, Name: "Old"}, nil)
		repo.On("Rename", mock.Anything, budgetID, "New").Return(nil)
		assert.NoError(t, newBudgetService(repo, members).Update(ctx, userID, budgetID, model.UpdateBudgetRequest{Name: new(" New ")}))
		repo.AssertExpectations(t)
	})
	t.Run("editor_cannot_rename", func(t *testing.T) {
		repo, members := &mockBudgetRepo{}, &mockBudgetMemberRepo{}
		members.On("Role", mock.Anything, budgetID, userID).Return(model.BudgetRoleEditor, nil)
		repo.On("GetById", mock.Anything, budgetID).Return(&model.Budget{ID: budgetID, Name: "Old"}, nil)
		err := newBudgetService(repo, members).Update(ctx, userID, budgetID, model.UpdateBudgetRequest{Name: new("New")})
		assert.Equal(t, http.StatusForbidden, errs.StatusOf(err))
		repo.AssertNotCalled(t, "Rename", mock.Anything, mock.Anything, mock.Anything)
	})
	t.Run("viewer_selects_with_unchanged_name", func(t *testing.T) {
		// Older clients send the whole budget when switching.
		repo, members := &mockBudgetRepo{}, &mockBudgetMemberRepo{}
		members.On("Role", mock.Anything, budgetID, userID).Return(model.BudgetRoleViewer, nil)
		repo.On("GetById", mock.Anything, budgetID).Return(&model.Budget{ID: budgetID, Name: "Home"}, nil)
		members.On("SetSelected", mock.Anything, userID, budgetID).Return(nil)
		req := model.UpdateBudgetRequest{Name: new("Home"), IsSelected: new(true)}
		assert.NoError(t, newBudgetService(repo, members).Update(ctx, userID, budgetID, req))
		members.AssertExpectations(t)
	})
	t.Run("non_member_is_not_found", func(t *testing.T) {
		repo, members := &mockBudgetRepo{}, &mockBudgetMemberRepo{}
		members.On("Role", mock.Anything, budgetID, userID).Return(model.BudgetRole(""), repository.ErrNotFound)
		err := newBudgetService(repo, members).Update(ctx, userID, budgetID, model.UpdateBudgetRequest{IsSelected: new(true)})
		assert.Equal(t, http.StatusNotFound, errs.StatusOf(err))
		members.AssertNotCalled(t, "SetSelected", mock.Anything, mock.Anything, mock.Anything)
	})
}
