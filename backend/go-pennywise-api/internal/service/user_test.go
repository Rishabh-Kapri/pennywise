package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
)

func TestUserService(t *testing.T) {
	budgetID := uuid.New()
	ctx := budgetCtxWith(budgetID)
	runRepoCalls(t, ctx, []repoCall[*mockUserRepo]{
		{
			method: "Search",
			args:   []any{budgetID, "alice"},
			answer: []model.User{{ID: uuid.New()}},
			call: func(ctx context.Context, repo *mockUserRepo) (any, error) {
				return NewUserService(repo).Search(ctx, "alice")
			},
		},
		{
			method: "Update",
			args:   []any{budgetID, mock.Anything},
			answer: &model.User{ID: uuid.New()},
			call: func(ctx context.Context, repo *mockUserRepo) (any, error) {
				return NewUserService(repo).Update(ctx, model.User{})
			},
		},
	})
}
