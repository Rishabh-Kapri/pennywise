package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/stretchr/testify/require"
)

func TestCategoryCreateResponseMatchesSavedRow(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	repo := m.categoryRepo
	created, err := repo.Create(ctx, model.Category{
		BudgetID: m.budgetID, CategoryGroupID: m.groupID, Name: "Training", Note: "Certification in March",
	})
	require.NoError(t, err)
	saved, err := repo.GetById(ctx, m.budgetID, created.ID)
	require.NoError(t, err)
	require.Equal(t, "Certification in March", saved.Note)
	t.Logf("create note=%q budget=%v created=%v", created.Note, created.BudgetID, created.CreatedAt)
	t.Logf("read note=%q budget=%v created=%v", saved.Note, saved.BudgetID, saved.CreatedAt)
	require.Equal(t, saved.Note, created.Note)
	require.Equal(t, saved.BudgetID, created.BudgetID)
	require.True(t, saved.CreatedAt.Equal(created.CreatedAt))
	require.True(t, saved.UpdatedAt.Equal(created.UpdatedAt))

	created.Name = "Training fees"
	require.NoError(t, repo.Update(ctx, m.budgetID, created.ID, *created))
	renamed, err := repo.GetById(ctx, m.budgetID, created.ID)
	require.NoError(t, err)
	require.Equal(t, created.Name, renamed.Name)
	require.Equal(t, saved.Note, renamed.Note)
	t.Logf("renamed=%q note=%q", renamed.Name, renamed.Note)
}
