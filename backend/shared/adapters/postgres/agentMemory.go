package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type agentMemoryRepo struct {
	BaseRepository
}

func NewAgentMemoryRepository(pool *pgxpool.Pool) repository.AgentMemoryRepository {
	return &agentMemoryRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *agentMemoryRepo) GetWorkingMemory(
	ctx context.Context,
	budgetID uuid.UUID,
	userID uuid.UUID,
) (*model.AgentWorkingMemory, error) {
	return queryOne(ctx, r, byName[model.AgentWorkingMemory], `
		SELECT id, budget_id, document, created_at, updated_at, deleted_at
		FROM working_memory
		WHERE budget_id = $1 AND user_id = $2 AND deleted_at IS NULL
		`, budgetID, userID)
}

func (r *agentMemoryRepo) GetLastObservedSequence(
	ctx context.Context,
	budgetID uuid.UUID,
	userID uuid.UUID,
	conversationID uuid.UUID,
) (int, error) {
	return queryValue[int](ctx, r, `
		SELECT COALESCE(MAX(sequence_end), 0)
		FROM observational_memory
		WHERE budget_id = $1 AND user_id = $2 AND conversation_id = $3 AND deleted_at IS NULL
		`, budgetID, userID, conversationID)
}

func (r *agentMemoryRepo) GetObservationalMemory(
	ctx context.Context,
	budgetID uuid.UUID,
	userID uuid.UUID,
	conversationID uuid.UUID,
) ([]model.AgentObservationalMemory, error) {
	return queryAll(ctx, r, byName[model.AgentObservationalMemory], `
		  SELECT id, budget_id, user_id, conversation_id, sequence_start, sequence_end, observations, current_task, suggested_response, created_at, updated_at
		  FROM observational_memory
		  WHERE budget_id = $1 AND user_id = $2 AND conversation_id = $3 AND deleted_at IS NULL
		`, budgetID, userID, conversationID)
}

func (r *agentMemoryRepo) CreateObservationalMemory(
	ctx context.Context,
	data model.AgentObservationalMemory,
) (*model.AgentObservationalMemory, error) {
	om := data

	obsJSON, err := json.Marshal(data.Observations)
	if err != nil {
		return nil, err
	}

	err = r.Executor(ctx).QueryRow(
		ctx, `
		  INSERT INTO observational_memory (
		    budget_id,
		    user_id,
		    conversation_id,
		    sequence_start,
		    sequence_end,
		    observations,
		    current_task,
		    suggested_response
		  ) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		  RETURNING id, created_at, updated_at
		`, data.BudgetID,
		data.UserID,
		data.ConversationID,
		data.SequenceStart,
		data.SequenceEnd,
		obsJSON,
		data.CurrentTask,
		data.SuggestedResponse,
	).Scan(&om.ID, &om.CreatedAt, &om.UpdatedAt)
	if err != nil {
		return nil, err
	}

	return &om, nil
}

func (r *agentMemoryRepo) PatchWorkingMemory(
	ctx context.Context,
	budgetID uuid.UUID,
	userID uuid.UUID,
	op repository.WorkingMemoryOp,
	path []string,
	value json.RawMessage,
) error {
	// JSONB subscript assignment creates intermediate objects, unlike jsonb_set.
	// Only the depth affects the SQL. All keys, including punctuation, stay bound.
	if len(path) == 0 {
		return errors.New("working memory path is required")
	}
	var target strings.Builder
	target.WriteString("document")
	for i, key := range path {
		if strings.TrimSpace(key) == "" {
			return errors.New("empty working memory path component")
		}
		fmt.Fprintf(&target, "[($1::text[])[%d]]", i+1)
	}

	// Older documents can hold a single object from the first add. Concatenating
	// with [] promotes it to a list without merging it into the next object.
	const list = `'[]'::jsonb || COALESCE(NULLIF(working_memory.document #> $1::text[], 'null'::jsonb), '[]'::jsonb)`
	var first, next string
	switch op {
	case repository.WorkingMemoryAdd:
		first = "jsonb_build_array($2::jsonb)"
		next = list + " || " + first
	case repository.WorkingMemoryReplace:
		first, next = "$2::jsonb", "$2::jsonb"
	case repository.WorkingMemoryRemove:
		first = "'[]'::jsonb"
		next = `(SELECT COALESCE(jsonb_agg(elem ORDER BY ord), '[]'::jsonb)
		         FROM jsonb_array_elements(` + list + `) WITH ORDINALITY AS items(elem, ord)
		         WHERE elem <> $2::jsonb)`
	default:
		return repository.ErrUnknownWorkingMemoryOp
	}
	query := fmt.Sprintf(`
		INSERT INTO working_memory (budget_id, user_id, %[1]s)
		VALUES ($3, $4, %[2]s)
		ON CONFLICT (budget_id, user_id) DO UPDATE
		SET %[1]s = %[3]s, updated_at = now()`, target.String(), first, next)
	return r.exec(ctx, query, path, string(value), budgetID, userID)
}
