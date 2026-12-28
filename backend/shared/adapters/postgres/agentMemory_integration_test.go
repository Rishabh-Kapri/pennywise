package postgres

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestPatchWorkingMemory(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	budget := newSeed(t, pool).budgetID
	user, other := uuid.New(), uuid.New()
	_, err := pool.Exec(ctx, "INSERT INTO auth_users(id) VALUES($1), ($2)", user, other)
	require.NoError(t, err)
	repo := NewAgentMemoryRepository(pool)
	patch := func(id uuid.UUID, op repository.WorkingMemoryOp, value string, path ...string) {
		t.Helper()
		require.NoError(t, repo.PatchWorkingMemory(ctx, budget, id, op, path, json.RawMessage(value)))
	}
	check := func(id uuid.UUID, want string) {
		t.Helper()
		got, err := repo.GetWorkingMemory(ctx, budget, id)
		require.NoError(t, err)
		require.JSONEq(t, want, string(got.Document))
	}

	const first, second = `{"alias":"subs","category":"Subscriptions"}`, `{"alias":"fuel","category":"Transport"}`
	patch(user, repository.WorkingMemoryAdd, first, "categoryAliases")
	check(user, `{"categoryAliases":[`+first+`]}`)
	patch(user, repository.WorkingMemoryAdd, second, "categoryAliases")
	check(user, `{"categoryAliases":[`+first+`,`+second+`]}`)

	patch(other, repository.WorkingMemoryReplace, `{"notes":"include pharmacies"}`, "queryPreferences", "medicalQueryStyle")
	patch(other, repository.WorkingMemoryAdd, first, "queryPreferences", "custom", "aliases")
	patch(other, repository.WorkingMemoryAdd, second, "queryPreferences", "custom", "aliases")
	patch(other, repository.WorkingMemoryRemove, first, "queryPreferences", "custom", "aliases")
	check(other, `{"queryPreferences":{"medicalQueryStyle":{"notes":"include pharmacies"},"custom":{"aliases":[`+second+`]}}}`)
	check(user, `{"categoryAliases":[`+first+`,`+second+`]}`)

	// Upgrade a single alias left by the former first-add behavior.
	patch(user, repository.WorkingMemoryReplace, first, "categoryAliases")
	patch(user, repository.WorkingMemoryAdd, second, "categoryAliases")
	check(user, `{"categoryAliases":[`+first+`,`+second+`]}`)
	patch(user, repository.WorkingMemoryRemove, second, "categoryAliases")
	check(user, `{"categoryAliases":[`+first+`]}`)
	require.Error(t, repo.PatchWorkingMemory(ctx, budget, user, repository.WorkingMemoryReplace, []string{"bad", ""}, json.RawMessage(first)))
}
