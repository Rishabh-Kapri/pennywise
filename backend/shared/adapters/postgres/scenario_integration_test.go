package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestScenarios(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	repo := NewScenarioRepository(m.pool)
	s := model.Scenario{ID: uuid.New(), Name: "Car", Items: []model.ScenarioItem{{Name: "Down payment", Amount: -200000, Date: "2027-01-10"}, {Name: "EMI", Amount: -15000, Date: "2027-02-05", Monthly: true, Until: "2030-01", AccountID: &m.checking}}}
	require.NoError(t, repo.SaveScenario(ctx, m.budgetID, s, true))
	s.Name = "Smaller car"
	require.NoError(t, repo.SaveScenario(ctx, m.budgetID, s, false))
	got, err := repo.Scenarios(ctx, m.budgetID)
	require.NoError(t, err)
	require.Equal(t, []model.Scenario{s}, got)
	require.ErrorIs(t, repo.SaveScenario(ctx, uuid.New(), s, false), repository.ErrNotFound, "another budget's")
	require.ErrorIs(t, repo.DeleteScenario(ctx, uuid.New(), s.ID), repository.ErrNotFound)
	require.NoError(t, repo.DeleteScenario(ctx, m.budgetID, s.ID))
}
