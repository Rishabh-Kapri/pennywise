package postgres

import (
	"context"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
)

// conversationRepo holds chat conversations and what their runs cost.
type conversationRepo struct {
	BaseRepository
}

const conversationColumns = `id, agent_key, user_id, budget_id, title, ` + agentMetadata + `, created_at, updated_at`

func (r *conversationRepo) GetAllConversations(
	ctx context.Context,
	userID uuid.UUID,
	budgetID uuid.UUID,
) ([]model.AgentConversation, error) {
	conversations, err := queryAll(ctx, r, byName[model.AgentConversation], `
		SELECT `+conversationColumns+`
		FROM conversations
		WHERE user_id = $1
			AND budget_id = $2
			AND deleted IS NULL
		ORDER BY updated_at DESC
	`, userID, budgetID)
	if err != nil || len(conversations) == 0 {
		return nil, err
	}

	ids := make([]uuid.UUID, len(conversations))
	for i, c := range conversations {
		ids[i] = c.ID
	}
	usage, err := r.usageGroupedBy(ctx, `ar.conversation_id`,
		`ar.budget_id = $1 AND ar.conversation_id = ANY($2)`, budgetID, ids)
	if err != nil {
		return nil, err
	}
	for i := range conversations {
		if u, ok := usage[conversations[i].ID]; ok {
			conversations[i].Usage = &u.ModelUsage
		}
	}
	return conversations, nil
}

// ConversationUsage implements [repository.AgentRepository].
func (r *conversationRepo) ConversationUsage(
	ctx context.Context,
	budgetID, conversationID uuid.UUID,
) (model.ConversationUsage, error) {
	out := model.ConversationUsage{Runs: map[uuid.UUID]model.ModelUsage{}}
	runs, err := r.usageGroupedBy(ctx, `ar.id`,
		`ar.budget_id = $1 AND ar.conversation_id = $2`, budgetID, conversationID)
	if err != nil {
		return out, err
	}
	total := model.ModelUsage{}
	var lastAt time.Time
	add := func(sum **int64, v *int64) {
		if v == nil {
			return
		}
		if *sum == nil {
			*sum = new(int64)
		}
		**sum += *v
	}
	for id, u := range runs {
		out.Runs[id] = u.ModelUsage
		total.Calls += u.Calls
		total.Cloud = total.Cloud || u.Cloud
		add(&total.InputTokens, u.InputTokens)
		add(&total.OutputTokens, u.OutputTokens)
		add(&total.CostMicros, u.CostMicros)
		if u.LastAt.After(lastAt) {
			lastAt, total.Model = u.LastAt, u.Model
		}
	}
	out.Total = total
	return out, nil
}

type groupedUsage struct {
	Key uuid.UUID
	model.ModelUsage
	LastAt time.Time
}

// usageGroupedBy totals llm_usage rows of agent runs (alias ar) matching where,
// grouped by key (a UUID column).
func (r *conversationRepo) usageGroupedBy(
	ctx context.Context,
	key, where string,
	args ...any,
) (map[uuid.UUID]groupedUsage, error) {
	rows, err := queryAll(ctx, r, byName[groupedUsage], `
		SELECT `+key+` AS key, count(*) AS calls, sum(u.input_tokens) AS input_tokens,
			sum(u.output_tokens) AS output_tokens, sum(u.cost_micros) AS cost_micros,
			COALESCE((array_agg(u.model ORDER BY u.created_at DESC, u.id DESC))[1], '') AS model,
			max(u.created_at) AS last_at,
            bool_or(u.provider <> 'ollama' OR u.model LIKE '%cloud') AS cloud
		FROM llm_usage u
		JOIN agent_runs ar ON ar.id = u.agent_run_id
		WHERE `+where+`
		GROUP BY 1`, args...)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]groupedUsage, len(rows))
	for _, g := range rows {
		out[g.Key] = g
	}
	return out, nil
}

func (r *conversationRepo) CreateConversation(
	ctx context.Context,
	params repository.CreateAgentConversationParams,
) (*model.AgentConversation, error) {
	metadata, err := marshalAgentMetadata(params.Metadata)
	if err != nil {
		return nil, err
	}
	return queryOne(ctx, r, byName[model.AgentConversation], `
		INSERT INTO conversations (user_id, budget_id, agent_key, title, metadata)
		VALUES ($1, $2, $3::agent_key, $4, $5::jsonb)
		RETURNING `+conversationColumns,
		params.UserID, params.BudgetID, params.AgentKey, params.Title, metadata,
	)
}

func (r *conversationRepo) GetConversationForUpdate(
	ctx context.Context,
	id uuid.UUID,
	userID uuid.UUID,
	budgetID uuid.UUID,
	agentKey string,
) (*model.AgentConversation, error) {
	conversation, err := queryOne(ctx, r, byName[model.AgentConversation], `
		SELECT `+conversationColumns+`
		FROM conversations
		WHERE id = $1
			AND user_id = $2
			AND budget_id = $3
			AND agent_key = $4::agent_key
			AND deleted IS NULL
		FOR UPDATE`, id, userID, budgetID, agentKey)
	return conversation, orNotFound(err, errConversationNotFound)
}

func (r *conversationRepo) GetConversation(
	ctx context.Context,
	id uuid.UUID,
	userID uuid.UUID,
	budgetID uuid.UUID,
) (*model.AgentConversation, error) {
	conversation, err := queryOne(ctx, r, byName[model.AgentConversation], `
		SELECT `+conversationColumns+`
		FROM conversations
		WHERE id = $1
			AND user_id = $2
			AND budget_id = $3
			AND deleted IS NULL`, id, userID, budgetID)
	return conversation, orNotFound(err, errConversationNotFound)
}

func (r *conversationRepo) UpdateConversation(
	ctx context.Context,
	conversationID uuid.UUID,
	data model.AgentConversation,
) error {
	if data.Title == nil {
		return nil
	}
	return r.exec(ctx,
		`UPDATE conversations SET title = $1, updated_at = now() WHERE id = $2 AND deleted IS NULL`,
		*data.Title, conversationID)
}

func (r *conversationRepo) DeleteConversation(
	ctx context.Context,
	conversationID uuid.UUID,
	userID uuid.UUID,
	budgetID uuid.UUID,
) error {
	if err := r.execOne(ctx, errConversationNotFound, `UPDATE conversations
		SET deleted = now(), updated_at = now()
		WHERE id = $1
			AND user_id = $2
			AND budget_id = $3
			AND deleted IS NULL`, conversationID, userID, budgetID); err != nil {
		return err
	}

	if err := r.exec(ctx, `UPDATE conversation_messages
		SET deleted = now(), updated_at = now()
		WHERE conversation_id = $1
			AND deleted IS NULL`, conversationID); err != nil {
		return err
	}

	// Tool input and output hold the user's data and are only kept to replay
	// the conversation, so they go with it rather than being soft-deleted.
	if err := r.exec(ctx, `DELETE FROM tool_invocations
		WHERE run_id IN (SELECT id FROM agent_runs WHERE conversation_id = $1)`, conversationID); err != nil {
		return err
	}

	return r.exec(ctx, `UPDATE agent_runs
		SET deleted = now(), updated_at = now()
		WHERE conversation_id = $1
			AND deleted IS NULL`, conversationID)
}
