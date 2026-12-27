package postgres

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func TestPipelineStepRepositoryStoresFallback(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewPipelineStepRepository(pool)

	_, budgetID := newOwnedBudget(t, pool)

	on := true
	for _, p := range []string{"message", "statement"} {
		if _, err := repo.Upsert(ctx, model.PipelineStepOverride{
			BudgetID: budgetID, Pipeline: p, Step: "check", Fallback: &on,
		}); err != nil {
			t.Fatal(err)
		}
	}

	got, err := repo.ListByBudgetAndPipeline(ctx, budgetID, "message")
	require.NoError(t, err)
	if len(got) != 1 || got[0].Pipeline != "message" || got[0].Fallback == nil || !*got[0].Fallback {
		t.Fatalf("overrides = %+v", got)
	}

	// Saving without it goes back to following the default.
	saved, err := repo.Upsert(ctx, model.PipelineStepOverride{BudgetID: budgetID, Pipeline: "message", Step: "check"})
	require.NoError(t, err)
	require.Nil(t, saved.Fallback, "fallback after clearing")
}
