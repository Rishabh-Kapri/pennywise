package postgres

import (
	"context"
	"encoding/json"
	stderrors "errors"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
)

// agentRunRepo holds agent runs, their tool calls and their totals.
type agentRunRepo struct {
	BaseRepository
}

func (r *agentRunRepo) GetAllConversationRuns(
	ctx context.Context,
	conversationID uuid.UUID,
) ([]model.AgentRun, error) {
	runs, err := queryAll(ctx, r, byName[model.AgentRun], `
		SELECT `+agentRunColumns+`
		FROM agent_runs
		WHERE conversation_id = $1
		AND deleted IS NULL`, conversationID)
	if err != nil || len(runs) == 0 {
		return nil, err
	}

	// Earlier runs are replayed to the model with their tool calls.
	runIDs := make([]uuid.UUID, len(runs))
	for i := range runs {
		runIDs[i] = runs[i].ID
	}
	invocations, err := queryAll(ctx, r, byName[model.ToolInvocation], `
		SELECT id, run_id, sequence, turn, COALESCE(tool_call_id, '') AS tool_call_id, tool_name, input, output,
			is_error, input_bytes, output_bytes, truncated, duration_ms, created_at
		FROM tool_invocations
		WHERE run_id = ANY($1)
		ORDER BY run_id, sequence`, runIDs)
	if err != nil {
		return nil, err
	}
	byRun := map[uuid.UUID][]model.ToolInvocation{}
	for _, inv := range invocations {
		byRun[inv.RunID] = append(byRun[inv.RunID], inv)
	}
	for i := range runs {
		runs[i].ToolInvocations = byRun[runs[i].ID]
	}
	return runs, nil
}

func (r *agentRunRepo) CreateRun(ctx context.Context, params repository.CreateAgentRunParams) (*model.AgentRun, error) {
	metadata, err := marshalAgentMetadata(params.Metadata)
	if err != nil {
		return nil, err
	}
	return queryOne(ctx, r, byName[model.AgentRun], `
		INSERT INTO agent_runs (
			agent_key, user_id, budget_id, conversation_id, status,
			model_provider, model_name, temperature, max_tokens, metadata
		) VALUES ($1::agent_key, $2, $3, $4, $5::agent_run_status, $6, $7, $8, $9, $10::jsonb)
		RETURNING `+agentRunColumns,
		params.AgentKey, params.UserID, params.BudgetID, params.ConversationID, model.AgentRunStatusQueued,
		params.ModelProvider, params.ModelName, params.Temperature, params.MaxTokens, metadata,
	)
}

func (r *agentRunRepo) StartJobRun(ctx context.Context, params repository.StartJobRunParams) (*model.AgentRun, error) {
	metadata, err := marshalAgentMetadata(params.Metadata)
	if err != nil {
		return nil, err
	}

	var run *model.AgentRun
	err = r.InTx(ctx, func(ctx context.Context) error {
		// Lock the job so two claims of it (a reaped attempt still finishing)
		// can't each make a run.
		existing, err := queryValue[*uuid.UUID](ctx, r,
			`SELECT agent_run_id FROM jobs WHERE id = $1 FOR UPDATE`, params.JobID)
		if err != nil {
			return orNotFound(err, notFoundError("Job"))
		}

		if existing != nil {
			// A retry: the run goes back to running and keeps what earlier
			// attempts spent.
			run, err = queryOne(ctx, r, byName[model.AgentRun], `
				UPDATE agent_runs
				SET status = 'RUNNING'::agent_run_status, completed_at = NULL, error = NULL,
					started_at = COALESCE(started_at, now()), updated_at = now()
				WHERE id = $1 AND budget_id = $2
				RETURNING `+agentRunColumns, *existing, params.BudgetID)
			if !stderrors.Is(err, repository.ErrNotFound) {
				return err
			}
			// The run was deleted: start a new one.
		}

		run, err = queryOne(ctx, r, byName[model.AgentRun], `
			INSERT INTO agent_runs (agent_key, user_id, budget_id, status, metadata, started_at)
			SELECT $1::agent_key, b.user_id, b.id, 'RUNNING'::agent_run_status, $3::jsonb, now()
			FROM budgets b WHERE b.id = $2
			RETURNING `+agentRunColumns, params.AgentKey, params.BudgetID, metadata)
		if err != nil {
			return orNotFound(err, notFoundError("Budget"))
		}
		return r.exec(ctx,
			`UPDATE jobs SET agent_run_id = $2, updated_at = now() WHERE id = $1`, params.JobID, run.ID)
	})
	if err != nil {
		return nil, err
	}
	return run, nil
}

func (r *agentRunRepo) GetRun(
	ctx context.Context,
	userID uuid.UUID,
	budgetID uuid.UUID,
	id uuid.UUID,
) (*model.AgentRun, error) {
	run, err := queryOne(ctx, r, byName[model.AgentRun], `
		SELECT `+agentRunColumns+`
		FROM agent_runs
		WHERE id = $1
			AND user_id = $2
			AND budget_id = $3
			AND deleted IS NULL`, id, userID, budgetID)
	return run, orNotFound(err, errRunNotFound)
}

func (r *agentRunRepo) UpdateRunStatus(
	ctx context.Context,
	id uuid.UUID,
	budgetID uuid.UUID,
	status model.AgentRunStatus,
	errorMessage *string,
) (*model.AgentRun, error) {
	run, err := queryOne(ctx, r, byName[model.AgentRun], `
		UPDATE agent_runs
		SET status = $3::agent_run_status,
			started_at = CASE
				WHEN $3::agent_run_status = 'RUNNING'::agent_run_status
					THEN COALESCE(started_at, now())
				ELSE started_at
			END,
			completed_at = CASE
				WHEN $3::agent_run_status IN (
					'COMPLETED'::agent_run_status,
					'FAILED'::agent_run_status,
					'CANCELLED'::agent_run_status
				)
					THEN COALESCE(completed_at, now())
				ELSE completed_at
			END,
			error = $4,
			updated_at = now()
		WHERE id = $1 AND budget_id = $2 AND deleted IS NULL
            AND (agent_key <> 'chat' OR status IN ('QUEUED', 'RUNNING'))
        RETURNING `+agentRunColumns, id, budgetID, status, errorMessage)
	// Cancellation and completion can race. Return the first terminal state.
	if stderrors.Is(err, repository.ErrNotFound) {
		run, err = queryOne(ctx, r, byName[model.AgentRun],
			`SELECT `+agentRunColumns+` FROM agent_runs WHERE id = $1 AND budget_id = $2 AND deleted IS NULL`, id, budgetID)
	}
	return run, orNotFound(err, errRunNotFound)
}

func (r *agentRunRepo) RecordRunResult(ctx context.Context, result repository.RecordAgentRunResult) error {
	return r.InTx(ctx, func(ctx context.Context) error {
		if err := r.exec(ctx, `DELETE FROM tool_invocations WHERE run_id = $1`, result.RunID); err != nil {
			return err
		}
		for i, inv := range result.ToolInvocations {
			sequence := inv.Sequence
			if sequence <= 0 {
				sequence = i + 1
			}
			turn := inv.Turn
			if turn <= 0 {
				turn = 1
			}
			input := inv.Input
			if len(input) == 0 {
				input = json.RawMessage(`{}`)
			}
			var output any
			if len(inv.Output) > 0 {
				output = string(inv.Output)
			}
			if err := r.exec(ctx, `
				INSERT INTO tool_invocations (
					run_id, budget_id, sequence, turn, tool_call_id, tool_name, input, output,
					is_error, input_bytes, output_bytes, truncated, duration_ms
				) VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8::jsonb, $9, $10, $11, $12, $13)`,
				result.RunID, result.BudgetID, sequence, turn, nullIfEmpty(inv.ToolCallID), inv.ToolName, string(input), output,
				inv.IsError, inv.InputBytes, inv.OutputBytes, inv.Truncated, inv.DurationMs,
			); err != nil {
				return err
			}
		}

		// llm_usage is the source of truth; these columns copy its totals for
		// the run's own turns. A sum is NULL when no call reported the value.
		return r.execOne(ctx, notFoundError("Agent run"), `
			UPDATE agent_runs ar
			SET stop_reason = $3,
				prompt_version = $4,
				input_tokens = u.input_tokens,
				output_tokens = u.output_tokens,
				cache_read_tokens = u.cache_read_tokens,
				cache_write_tokens = u.cache_write_tokens,
				cost_micros = u.cost_micros,
				resolved_provider = u.provider,
				resolved_model = u.model,
				turn_count = u.turns,
				tool_call_count = (SELECT count(*) FROM tool_invocations ti WHERE ti.run_id = ar.id),
				updated_at = now()
			FROM (
				SELECT
					count(*) AS turns,
					sum(input_tokens) AS input_tokens,
					sum(output_tokens) AS output_tokens,
					sum(cache_read_tokens) AS cache_read_tokens,
					sum(cache_write_tokens) AS cache_write_tokens,
					sum(cost_micros) AS cost_micros,
					(array_agg(provider ORDER BY created_at DESC, id DESC))[1] AS provider,
					(array_agg(model ORDER BY created_at DESC, id DESC))[1] AS model
				FROM llm_usage
				WHERE agent_run_id = $1
					-- A chat run's titles and embeddings aren't its turns; a
					-- pipeline run's every call is its work.
					AND (purpose = 'agent_turn'
						OR (SELECT agent_key FROM agent_runs WHERE id = $1) <> 'chat'::agent_key)
			) u
			WHERE ar.id = $1 AND ar.budget_id = $2`,
			result.RunID, result.BudgetID, nullIfEmpty(result.StopReason), nullIfEmpty(result.PromptVersion),
		)
	})
}

// agentRunColumns is what every agent run read selects.
const agentRunColumns = `id, agent_key, user_id, budget_id, conversation_id, status,
	model_provider, model_name, temperature, max_tokens, error,
	` + agentMetadata + `, started_at, completed_at, created_at, updated_at,
	stop_reason, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens,
	cost_micros, prompt_version, resolved_provider, resolved_model, turn_count, tool_call_count`
