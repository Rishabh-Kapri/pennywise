package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
)

func TestCategoryGroupService(t *testing.T) {
	budgetID, groupID := uuid.New(), uuid.New()
	ctx := budgetCtxWith(budgetID)
	ofBudget := mock.MatchedBy(func(g model.CategoryGroup) bool { return g.Name == "Savings" && g.BudgetID == budgetID })
	runRepoCalls(t, ctx, []repoCall[*mockCategoryGroupRepo]{
		{
			method: "GetAll",
			args:   []any{budgetID},
			answer: []model.CategoryGroup{{ID: groupID, Name: "Bills"}},
			call: func(ctx context.Context, repo *mockCategoryGroupRepo) (any, error) {
				return NewCategoryGroupService(repo).GetAll(ctx, "")
			},
		},
		{
			method: "GetAll",
			args:   []any{budgetID},
			answer: []model.CategoryGroup{{ID: groupID, Name: "Bills"}},
			call: func(ctx context.Context, repo *mockCategoryGroupRepo) (any, error) {
				return NewCategoryGroupService(repo).GetAll(ctx, "2025-01")
			},
		},
		{
			method: "Create",
			args:   []any{ofBudget},
			answer: &model.CategoryGroup{ID: groupID, Name: "Savings"},
			call: func(ctx context.Context, repo *mockCategoryGroupRepo) (any, error) {
				return NewCategoryGroupService(repo).Create(ctx, model.CategoryGroup{Name: "Savings"})
			},
		},
		{
			method: "Update",
			args:   []any{budgetID, groupID, mock.Anything},
			call: func(ctx context.Context, repo *mockCategoryGroupRepo) (any, error) {
				return nil, NewCategoryGroupService(repo).Update(ctx, groupID, model.CategoryGroup{Name: "Updated"})
			},
		},
		{
			method: "DeleteById",
			args:   []any{budgetID, groupID},
			call: func(ctx context.Context, repo *mockCategoryGroupRepo) (any, error) {
				return nil, NewCategoryGroupService(repo).DeleteById(ctx, groupID)
			},
		},
	})
}
