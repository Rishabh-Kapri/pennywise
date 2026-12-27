package postgres

import (
	"context"
	"encoding/json"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// agentRepo is every table an agent writes; only metadata is common to them.
type agentRepo struct {
	BaseRepository
	conversationRepo
	conversationMessageRepo
	agentRunRepo
}

// agentMetadata reads anything but a JSON object as an empty one.
const agentMetadata = `CASE WHEN jsonb_typeof(metadata) = 'object' THEN metadata ELSE '{}' END AS metadata`

var (
	errConversationNotFound = errs.New(errs.CodeAgentConversationNotFound, "agent conversation not found")
	errRunNotFound          = errs.New(errs.CodeAgentRunNotFound, "agent run not found")
)

func NewAgentRepository(pool *pgxpool.Pool) repository.AgentRepository {
	base := NewBaseRepository(pool)
	return &agentRepo{base, conversationRepo{base}, conversationMessageRepo{base}, agentRunRepo{base}}
}

func (r *agentRepo) UpdateEntityMetadata(
	ctx context.Context,
	entity string,
	id uuid.UUID,
	data map[string]any,
) error {
	var table string
	switch entity {
	case "run":
		table = "agent_runs"
	case "conversation":
		table = "conversations"
	case "message":
		table = "conversation_messages"
	default:
		return errs.New(errs.CodeInternalError, "invalid entity type")
	}

	dataJSON, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return r.exec(ctx,
		"UPDATE "+table+" SET metadata = COALESCE(metadata, '{}'::jsonb) || $2::jsonb WHERE id = $1",
		id, json.RawMessage(dataJSON))
}

func marshalAgentMetadata(metadata map[string]any) (string, error) {
	if metadata == nil {
		return "{}", nil
	}
	raw, err := json.Marshal(metadata)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}
