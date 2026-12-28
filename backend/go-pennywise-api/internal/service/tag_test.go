package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestTagService(t *testing.T) {
	budgetID, tagID := uuid.New(), uuid.New()
	ctx := budgetCtxWith(budgetID)
	ofBudget := mock.MatchedBy(func(tag model.Tag) bool { return tag.Name == "groceries" && tag.BudgetID == budgetID })
	runRepoCalls(t, ctx, []repoCall[*mockTagRepo]{
		{
			method: "GetAll",
			args:   []any{budgetID},
			answer: []model.Tag{{ID: tagID, Name: "food"}},
			call: func(ctx context.Context, repo *mockTagRepo) (any, error) {
				return NewTagService(repo).GetAll(ctx)
			},
		},
		{
			method: "Search",
			args:   []any{budgetID, "foo"},
			answer: []model.Tag{{Name: "food"}},
			call: func(ctx context.Context, repo *mockTagRepo) (any, error) {
				return NewTagService(repo).Search(ctx, "foo")
			},
		},
		{
			method: "GetById",
			args:   []any{budgetID, tagID},
			answer: &model.Tag{ID: tagID},
			call: func(ctx context.Context, repo *mockTagRepo) (any, error) {
				return NewTagService(repo).GetById(ctx, tagID)
			},
		},
		{
			method: "Create",
			args:   []any{ofBudget},
			answer: &model.Tag{ID: tagID, Name: "groceries", BudgetID: budgetID},
			call: func(ctx context.Context, repo *mockTagRepo) (any, error) {
				return NewTagService(repo).Create(ctx, model.Tag{Name: "groceries"})
			},
		},
		{
			method: "Update",
			args:   []any{budgetID, tagID, mock.Anything},
			call: func(ctx context.Context, repo *mockTagRepo) (any, error) {
				return nil, NewTagService(repo).Update(ctx, tagID, model.Tag{Name: "updated"})
			},
		},
		{
			method: "DeleteById",
			args:   []any{budgetID, tagID},
			call: func(ctx context.Context, repo *mockTagRepo) (any, error) {
				return nil, NewTagService(repo).DeleteById(ctx, tagID)
			},
		},
	})
}

func TestTagService_BlankNameRejected(t *testing.T) {
	ctx := budgetCtxWith(uuid.New())
	svc := NewTagService(&mockTagRepo{})
	assert.ErrorIs(t, svc.Update(ctx, uuid.New(), model.Tag{Name: "  "}), ErrTagNameRequired)
	_, err := svc.Create(ctx, model.Tag{Name: ""})
	assert.ErrorIs(t, err, ErrTagNameRequired)
}
