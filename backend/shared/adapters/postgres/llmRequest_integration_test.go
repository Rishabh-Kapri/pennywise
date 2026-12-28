package postgres

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func TestLLMRequests(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	repo := NewLLMUsageRepository(m.pool)
	run, user := uuid.New(), uuid.New()
	_, err := m.pool.Exec(ctx, `INSERT INTO auth_users(id) VALUES($1)`, user)
	require.NoError(t, err)
	_, err = m.pool.Exec(ctx, `INSERT INTO agent_runs(id,budget_id,user_id,agent_key,status) VALUES($1,$2,$3,'pipeline','RUNNING')`, run, m.budgetID, user)
	require.NoError(t, err)

	call := model.LLMUsage{BudgetID: &m.budgetID, AgentRunID: &run, Purpose: model.LLMPurposePipelineCheck, Provider: "ollama", Model: "local"}
	require.NoError(t, repo.Record(ctx, call), "a call with nothing to keep")
	parts := []model.LLMRequestPart{{Role: model.LLMRequestMessage, Text: "Rs. 640 at [name 1] <b>"}}
	call.Request, call.Provider = &model.LLMRequest{Filter: model.LLMPrivacyRedacted, Parts: parts}, "openrouter"
	require.NoError(t, repo.Record(ctx, call))

	sent, err := repo.Requests(ctx, m.budgetID, run)
	require.NoError(t, err)
	require.Len(t, sent, 1)
	require.Equal(t, parts, sent[0].Parts)
	require.Equal(t, model.LLMPrivacyRedacted, sent[0].Filter)
	require.True(t, sent[0].Cloud)

	sent, err = repo.Requests(ctx, uuid.New(), run)
	require.NoError(t, err)
	require.Empty(t, sent, "another budget")

	var allowed bool
	require.NoError(t, m.pool.QueryRow(ctx, `SELECT has_table_privilege('pennywise_agent_ro','llm_requests','SELECT')`).Scan(&allowed))
	require.False(t, allowed, "the chat's SQL can't read messages")
	_, err = m.pool.Exec(ctx, `DELETE FROM llm_usage WHERE agent_run_id=$1`, run)
	require.NoError(t, err)
	var left int
	require.NoError(t, m.pool.QueryRow(ctx, `SELECT count(*) FROM llm_requests`).Scan(&left))
	require.Zero(t, left)
}
