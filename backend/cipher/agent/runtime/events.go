package agent

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// ChatEvents sends chat events to a budget's websocket clients through
// go-pennywise-api.
type ChatEvents struct {
	redis *redis.Client
}

// NewChatEvents sends events over client; nil sends none.
func NewChatEvents(client *redis.Client) *ChatEvents {
	return &ChatEvents{redis: client}
}

// Publish sends one chat event. conversationId may be blank.
func (e *ChatEvents) Publish(
	ctx context.Context,
	budgetId uuid.UUID,
	userId uuid.UUID,
	conversationId string,
	messageId string,
	eventType string,
	message any,
) {
	if e == nil || e.redis == nil {
		return
	}

	log := logger.Logger(ctx)
	data := map[string]any{
		"id":      messageId,
		"message": message,
		"type":    eventType,
	}
	if runID, ok := llmusage.AgentRunFrom(ctx); ok {
		data["runId"] = runID
	}
	dataJSON, err := json.Marshal(data)
	if err != nil {
		log.Error("error while marshaling redis pubsub event data", "type", eventType, "error", err)
		return
	}

	values := map[string]any{
		"eventName": string(sharedModel.AgentEventChatStream),
		"budgetId":  budgetId.String(),
		"userId":    userId.String(),
		"data":      string(dataJSON),
	}
	if conversationId != "" {
		values["conversationId"] = conversationId
	}

	if err := e.redis.XAdd(ctx, &redis.XAddArgs{
		Stream: sharedModel.AgentEventsRedisStream,
		Values: values,
	}).Err(); err != nil {
		log.Error("error while sending redis pubsub event", "type", eventType, "error", err)
	}
}
