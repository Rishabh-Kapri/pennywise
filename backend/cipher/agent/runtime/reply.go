package agent

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// reply is the answer a run is writing: shown in the chat as it comes, and
// kept as the parts its message is saved with.
type reply struct {
	events         *ChatEvents // nil when the run isn't streamed
	budgetID       uuid.UUID
	userID         uuid.UUID
	conversationID string
	messageID      string
	parts          []sharedModel.MessagePart
}

// publish sends a chat event about the reply. A run that isn't streamed sends
// none.
func (r *reply) publish(ctx context.Context, eventType string, message any) {
	if r.events != nil {
		r.events.Publish(ctx, r.budgetID, r.userID, r.conversationID, r.messageID, eventType, message)
	}
}

func (r *reply) addText(kind sharedModel.MessageType, text string) {
	if strings.TrimSpace(text) != "" {
		r.parts = append(r.parts, sharedModel.MessagePart{Type: kind, Content: &text})
	}
}

// addToolCall shows a finished call. resultJSON is done.result marshalled.
func (r *reply) addToolCall(
	ctx context.Context,
	call sharedModel.ToolCall,
	done toolExecution,
	resultJSON json.RawMessage,
) {
	if done.tool == nil {
		return
	}

	// Normalizers assume a success payload, so a failed result makes this error
	// out; the call is still recorded as an invocation.
	normalized, err := done.tool.Normalize(call, resultJSON)
	if err != nil {
		normalized = nil
	}
	if normalized != nil {
		part := sharedModel.MessagePart{
			Type:        sharedModel.MessageTypeToolCall,
			DisplayName: &normalized.DisplayName,
			Summary:     &normalized.Summary,
			Result:      normalized.Result,
		}
		if call.ID != "" {
			part.ID = &call.ID
		}
		r.parts = append(r.parts, part)
	}

	event := toolCallEvent(call, done.tool.GetNormalizedName(true))
	switch {
	case done.result.IsError:
		// Surface the failure rather than leaving the UI spinner running forever.
		event["summary"], event["isError"] = "Failed", true
	case normalized != nil:
		event["displayName"] = normalized.DisplayName
		event["summary"], event["result"] = normalized.Summary, string(normalized.Result)
		r.publish(ctx, "tool_call", event)
		return
	}
	// A normalizer may decline to display a result. The event still completes
	// the pending UI entry so it does not keep animating indefinitely.
	if event["displayName"] != "" {
		r.publish(ctx, "tool_call", event)
	}
}

func toolCallEvent(call sharedModel.ToolCall, displayName string) map[string]any {
	return map[string]any{"id": call.ID, "name": call.Name, "displayName": displayName}
}
