package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/stretchr/testify/require"
)

func TestCategoryGroupCreateResponseMatchesSavedRow(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	repo := NewCategoryGroupRepository(m.pool)
	created, err := repo.Create(ctx, model.CategoryGroup{BudgetID: m.budgetID, Name: "Training", Hidden: true})
	require.NoError(t, err)

	base := NewBaseRepository(m.pool)
	saved, err := queryOne(ctx, &base, byName[model.CategoryGroup], `
		SELECT id, name, budget_id, hidden, is_system, deleted, created_at, updated_at
		FROM category_groups WHERE id = $1`, created.ID)
	require.NoError(t, err)
	t.Logf("create budget=%v hidden=%v created=%v", created.BudgetID, created.Hidden, created.CreatedAt)
	t.Logf("read budget=%v hidden=%v created=%v", saved.BudgetID, saved.Hidden, saved.CreatedAt)
	require.Equal(t, saved.Name, created.Name)
	require.Equal(t, saved.BudgetID, created.BudgetID)
	require.Equal(t, saved.Hidden, created.Hidden)
	require.True(t, saved.CreatedAt.Equal(created.CreatedAt))
	require.True(t, saved.UpdatedAt.Equal(created.UpdatedAt))
}
