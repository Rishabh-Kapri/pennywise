package handler

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/worker"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

type ownersModels struct{ owner uuid.UUID }

func (o ownersModels) ListUsableForBudget(context.Context, uuid.UUID, ...model.LLMModelKind) ([]model.UserLLMModel, error) {
	return []model.UserLLMModel{{ID: uuid.New(), UserID: o.owner}}, nil
}

func TestOnlyTheOwnerShowsAModelEverything(t *testing.T) {
	owner := uuid.New()
	h := &Try{Deps: worker.TryDeps{Models: ownersModels{owner}}}
	ctx := utils.WithBudgetID(context.Background(), uuid.New())

	picks := map[string]factory.Pick{"extract": {ModelID: uuid.New()}}
	allowed, err := h.showAll(ctx, uuid.New(), picks)
	require.NoError(t, err)
	require.False(t, allowed, "an editor of the budget")
	require.False(t, picks["extract"].ShowAll)

	allowed, err = h.showAll(ctx, owner, picks)
	require.NoError(t, err)
	require.True(t, allowed)
	require.True(t, picks["extract"].ShowAll)
}
