package postgres

import (
	"context"
	"encoding/json"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
)

type conversationMessageRepo struct {
	BaseRepository
}

const conversationMessageColumns = `id, conversation_id, run_id, sequence, role, content, ` + agentMetadata + `,
	created_at, updated_at`

func (r *conversationMessageRepo) CreateConversationMessage(
	ctx context.Context,
	params repository.CreateConversationMessageParams,
) (*model.ConversationMessage, error) {
	metadata, err := marshalAgentMetadata(params.Metadata)
	if err != nil {
		return nil, err
	}
	message, err := queryOne(ctx, r, byName[model.ConversationMessage], `
		WITH next_message AS (
			SELECT COALESCE(MAX(sequence), 0) + 1 AS sequence
			FROM conversation_messages
			WHERE conversation_id = $1
		)
		INSERT INTO conversation_messages (conversation_id, run_id, sequence, role, content, metadata)
		SELECT $1, $2, sequence, $3, $4::jsonb, $5::jsonb
		FROM next_message
		RETURNING `+conversationMessageColumns,
		params.ConversationID, params.RunID, params.Role, params.Content, metadata,
	)
	if err != nil {
		return nil, err
	}
	if err := r.exec(ctx, `UPDATE conversations SET updated_at = now() WHERE id = $1`, params.ConversationID); err != nil {
		return nil, err
	}
	return message, nil
}

func (r *conversationMessageRepo) ListConversationMessages(
	ctx context.Context,
	conversationID uuid.UUID,
	runID *uuid.UUID,
) ([]model.ConversationMessage, error) {
	return queryList(ctx, r, byName[model.ConversationMessage], `
		SELECT `+conversationMessageColumns+`
		FROM conversation_messages
		WHERE conversation_id = $1 AND deleted IS NULL AND ($2::uuid IS NULL OR run_id = $2)
		ORDER BY sequence ASC`, conversationID, runID)
}

func (r *conversationMessageRepo) UpdateConversationMessageContent(
	ctx context.Context,
	messageID uuid.UUID,
	data []model.MessagePart,
) error {
	dataJSON, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return r.exec(ctx,
		`UPDATE conversation_messages SET content = content || $2 WHERE id = $1`, messageID, json.RawMessage(dataJSON))
}
