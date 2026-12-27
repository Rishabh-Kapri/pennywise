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
	"github.com/jackc/pgx/v5"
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
	var memory model.AgentWorkingMemory

	err := r.Executor(ctx).QueryRow(
		ctx,
		`
		SELECT id, budget_id, document, created_at, updated_at, deleted_at
		FROM working_memory
		WHERE budget_id = $1 AND user_id = $2 AND deleted_at IS NULL
		`, budgetID, userID).Scan(
		&memory.ID,
		&memory.BudgetID,
		&memory.Document,
		&memory.CreatedAt,
		&memory.UpdatedAt,
		&memory.DeletedAt,
	)
	if err != nil {
		return nil, err
	}

	return &memory, nil
}

func (r *agentMemoryRepo) GetLastObservedSequence(
	ctx context.Context,
	budgetID uuid.UUID,
	userID uuid.UUID,
	conversationID uuid.UUID,
) (int, error) {
	var sequence int

	err := r.Executor(ctx).QueryRow(
		ctx,
		`
		SELECT sequence_end
		FROM observational_memory
		WHERE budget_id = $1 AND user_id = $2 AND conversation_id = $3 AND deleted_at IS NULL
		ORDER BY sequence_end DESC
		LIMIT 1
		`, budgetID, userID, conversationID).Scan(&sequence)

	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}

	if err != nil {
		return 0, err
	}

	return sequence, nil
}

func (r *agentMemoryRepo) GetObservationalMemory(
	ctx context.Context,
	budgetID uuid.UUID,
	userID uuid.UUID,
	conversationID uuid.UUID,
) ([]model.AgentObservationalMemory, error) {
	var oms []model.AgentObservationalMemory

	rows, err := r.Executor(ctx).Query(
		ctx, `
		  SELECT id, budget_id, user_id, conversation_id, sequence_start, sequence_end, observations, current_task, suggested_response, created_at, updated_at
		  FROM observational_memory
		  WHERE budget_id = $1 AND user_id = $2 AND conversation_id = $3 AND deleted_at IS NULL
		`, budgetID, userID, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var om model.AgentObservationalMemory
		var obsJSON []byte

		if err := rows.Scan(
			&om.ID,
			&om.BudgetID,
			&om.UserID,
			&om.ConversationID,
			&om.SequenceStart,
			&om.SequenceEnd,
			&obsJSON,
			&om.CurrentTask,
			&om.SuggestedResponse,
			&om.CreatedAt,
			&om.UpdatedAt,
		); err != nil {
			return nil, err
		}

		if err := json.Unmarshal(obsJSON, &om.Observations); err != nil {
			return nil, err
		}
		oms = append(oms, om)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return oms, err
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
	_, err := r.Executor(ctx).Exec(ctx, query, path, string(value), budgetID, userID)
	return err
}
