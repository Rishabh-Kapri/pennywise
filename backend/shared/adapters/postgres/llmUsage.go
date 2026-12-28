package postgres

import (
	"context"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type llmUsageRepo struct {
	BaseRepository
}

func NewLLMUsageRepository(pool *pgxpool.Pool) repository.LLMUsageRepository {
	return &llmUsageRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *llmUsageRepo) Record(ctx context.Context, u model.LLMUsage) error {
	purpose := u.Purpose
	if purpose == "" {
		purpose = model.LLMPurposeOther
	}
	status := u.Status
	if status == "" {
		status = model.LLMUsageStatusOK
	}
	latency := u.LatencyMs
	if latency < 0 {
		latency = 0
	}
	// A call without a provider cost takes its model's price, if it has one.
	var filter *model.LLMPrivacyMode
	var parts []model.LLMRequestPart
	if u.Request != nil {
		filter, parts = &u.Request.Filter, u.Request.Parts
	}
	return r.exec(ctx, `WITH call AS (INSERT INTO llm_usage (
			budget_id, user_id, agent_run_id, purpose, provider, model, prompt_version,
			input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, cost_micros,
			latency_ms, stop_reason, status, error, model_id, cost_estimated
		)
		SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11,
			COALESCE($12::bigint, est.cost), $13, $14, $15, $16, $17,
			$12::bigint IS NULL AND est.cost IS NOT NULL
		FROM (
			SELECT (
				SELECT llm_call_cost_micros($15::text, $8::integer, $9::integer,
					m.price_per_call_micros, m.price_input_per_mtok_micros, m.price_output_per_mtok_micros)
				FROM user_llm_models m WHERE m.id = $17::uuid
			) AS cost
		) est RETURNING id)
		INSERT INTO llm_requests (usage_id, filter, parts)
		SELECT id, $18, $19::jsonb FROM call WHERE $18::text IS NOT NULL`,
		u.BudgetID, u.UserID, u.AgentRunID, string(purpose), u.Provider, u.Model, u.PromptVersion,
		u.InputTokens, u.OutputTokens, u.CacheReadTokens, u.CacheWriteTokens, u.CostMicros,
		latency, u.StopReason, string(status), u.Error, u.ModelID,
		filter, parts,
	)
}

func (r *llmUsageRepo) Requests(ctx context.Context, budgetID, runID uuid.UUID) ([]model.LLMSentRequest, error) {
	return queryList(ctx, r, byName[model.LLMSentRequest], `
		SELECT u.purpose, u.provider, u.model, (u.provider <> 'ollama' OR u.model LIKE '%cloud') AS cloud, u.status,
			q.filter, q.parts, q.created_at AS sent_at
		FROM llm_requests q JOIN llm_usage u ON u.id = q.usage_id
		WHERE u.budget_id = $1 AND u.agent_run_id = $2
		ORDER BY q.created_at, u.id`, budgetID, runID)
}

// usageTotalsSQL is the aggregate list every Summary query selects, named for
// model.LLMUsageTotals.
const usageTotalsSQL = `count(*) AS calls,
	count(*) FILTER (WHERE status <> 'ok') AS failed_calls,
	count(*) FILTER (WHERE cost_micros IS NULL) AS unpriced_calls,
	count(*) FILTER (WHERE cost_estimated) AS estimated_calls,
	COALESCE(sum(input_tokens), 0) AS input_tokens,
	COALESCE(sum(output_tokens), 0) AS output_tokens,
	COALESCE(sum(cache_read_tokens), 0) AS cache_read_tokens,
	COALESCE(sum(cost_micros), 0) AS cost_micros`

func (r *llmUsageRepo) Summary(
	ctx context.Context,
	budgetID uuid.UUID,
	since time.Time,
	tz string,
) (model.LLMUsageSummary, error) {
	summary := model.LLMUsageSummary{
		Since: since, Days: []model.LLMUsageDay{}, ByPurpose: []model.LLMUsageGroup{}, ByModel: []model.LLMUsageGroup{},
	}
	totals, err := queryOne(ctx, r, byName[model.LLMUsageTotals],
		`SELECT `+usageTotalsSQL+` FROM llm_usage WHERE budget_id = $1 AND created_at >= $2`, budgetID, since)
	if err != nil || totals.Calls == 0 {
		return summary, err
	}
	summary.Totals = *totals

	summary.Days, err = queryList(ctx, r, byName[model.LLMUsageDay], `
		SELECT to_char((created_at AT TIME ZONE $3)::date, 'YYYY-MM-DD') AS date, `+usageTotalsSQL+`
		FROM llm_usage WHERE budget_id = $1 AND created_at >= $2
		GROUP BY 1 ORDER BY 1`, budgetID, since, tz)
	if err != nil {
		return summary, err
	}

	groups := func(keyCols string) ([]model.LLMUsageGroup, error) {
		return queryList(ctx, r, byName[model.LLMUsageGroup], `
			SELECT `+keyCols+`, `+usageTotalsSQL+`
			FROM llm_usage WHERE budget_id = $1 AND created_at >= $2
			GROUP BY 1, 2 ORDER BY sum(cost_micros) DESC NULLS LAST, count(*) DESC`, budgetID, since)
	}
	if summary.ByPurpose, err = groups(`purpose AS key, '' AS provider`); err != nil {
		return summary, err
	}
	summary.ByModel, err = groups(`model AS key, provider`)
	return summary, err
}
