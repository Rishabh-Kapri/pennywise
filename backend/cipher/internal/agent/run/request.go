package run

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	agent "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/runtime"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// metadataToolCalls is the run metadata key that held a run's
// []runToolCall before tool calls moved to tool_invocations. Only runs from
// before then have it; it is still read to replay them.
const metadataToolCalls = "toolCalls"

// runToolCall is one tool call as replay needs it: what was asked and what the
// tool returned (the marshalled sharedModel.ToolResult).
type runToolCall struct {
	ID     string          `json:"id,omitempty"`
	Name   string          `json:"name,omitempty"`
	Args   map[string]any  `json:"args"`
	Result json.RawMessage `json:"result"`
}

// replayAssistant turns a stored assistant reply back into the messages the
// model saw: the text before its tool calls with the calls, their results, then
// the text after them.
//
// Message parts keep the order the model produced them in, and replaying them
// in another misrepresents the conversation. Hidden tools (such as
// update_working_memory) render no tool-call part, so their calls have no
// position in the content: without one, all the text is the post-tool answer.
func replayAssistant(
	msg sharedModel.ConversationMessage,
	parts []sharedModel.MessagePart,
	stored []runToolCall,
) []sharedModel.AgentMessage {
	var before []sharedModel.MessagePart
	after := parts
	firstCall := slices.IndexFunc(parts, func(p sharedModel.MessagePart) bool {
		return p.Type == sharedModel.MessageTypeToolCall
	})
	if firstCall >= 0 && len(stored) > 0 {
		before, after = parts[:firstCall], parts[firstCall:]
	}

	var messages []sharedModel.AgentMessage
	if len(stored) > 0 {
		calls := make([]sharedModel.ToolCall, 0, len(stored))
		var results []sharedModel.AgentMessage
		for _, s := range stored {
			args := json.RawMessage("{}")
			if len(s.Args) > 0 {
				if encoded, err := json.Marshal(s.Args); err == nil {
					args = encoded
				}
			}
			call := sharedModel.ToolCall{ID: s.ID, Name: s.Name, Arguments: args}
			result := toolResultFromRaw(s.Result, call)
			calls = append(calls, call)
			results = append(results, sharedModel.AgentMessage{
				Sequence:   msg.Sequence,
				Role:       sharedModel.RoleTool,
				CreatedAt:  msg.CreatedAt,
				ToolResult: &result,
			})
		}
		messages = append(messages, sharedModel.AgentMessage{
			Sequence:  msg.Sequence,
			Role:      sharedModel.RoleAssistant,
			Content:   contentBlocksFromMessageParts(before...),
			CreatedAt: msg.CreatedAt,
			ToolCalls: calls,
		})
		messages = append(messages, results...)
	}
	if content := contentBlocksFromMessageParts(after...); len(content) > 0 {
		messages = append(messages, sharedModel.AgentMessage{
			Sequence:  msg.Sequence,
			Role:      msg.Role,
			Content:   content,
			CreatedAt: msg.CreatedAt,
		})
	}
	return messages
}

// runToolCalls returns an earlier run's tool calls for replay: its
// tool_invocations rows, or for a run from before those, its metadata.
func runToolCalls(run sharedModel.AgentRun) []runToolCall {
	if len(run.ToolInvocations) > 0 {
		calls := make([]runToolCall, 0, len(run.ToolInvocations))
		for _, inv := range run.ToolInvocations {
			var args map[string]any
			if _, cut := agent.TruncatedPreview(inv.Input); !cut {
				_ = json.Unmarshal(inv.Input, &args)
			}
			result := inv.Output
			if preview, cut := agent.TruncatedPreview(inv.Output); cut {
				// Only the start of a large result was kept: replay it as text.
				encoded, err := json.Marshal(sharedModel.ToolResult{
					ToolCallId: inv.ToolCallID,
					Name:       inv.ToolName,
					IsError:    inv.IsError,
					Content:    llm.TextBlocks("[result too large to keep; it began:]\n" + preview),
				})
				if err == nil {
					result = encoded
				}
			}
			calls = append(calls, runToolCall{
				ID:     inv.ToolCallID,
				Name:   inv.ToolName,
				Args:   args,
				Result: result,
			})
		}
		return calls
	}

	if run.Metadata[metadataToolCalls] == nil {
		return nil
	}
	var calls []runToolCall
	payload, err := json.Marshal(run.Metadata[metadataToolCalls])
	if err == nil {
		_ = json.Unmarshal(payload, &calls)
	}
	return calls
}

func toolResultFromRaw(raw json.RawMessage, call sharedModel.ToolCall) sharedModel.ToolResult {
	result := sharedModel.ToolResult{
		ToolCallId: call.ID,
		Name:       call.Name,
	}
	if len(raw) == 0 || strings.EqualFold(strings.TrimSpace(string(raw)), "null") {
		return result
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		text := string(raw)
		var decodedText string
		if err := json.Unmarshal(raw, &decodedText); err == nil {
			text = decodedText
		}
		result.Content = llm.TextBlocks(text)
	}
	if result.ToolCallId == "" {
		result.ToolCallId = call.ID
	}
	if result.Name == "" {
		result.Name = call.Name
	}
	return result
}

func conversationMessageParts(raw json.RawMessage) []sharedModel.MessagePart {
	if len(raw) == 0 {
		return nil
	}

	var parts []sharedModel.MessagePart
	if err := json.Unmarshal(raw, &parts); err != nil {
		var message struct {
			Parts []sharedModel.MessagePart `json:"parts"`
		}
		if err := json.Unmarshal(raw, &message); err != nil {
			return nil
		}
		parts = message.Parts
	}

	return parts
}

func contentBlocksFromMessageParts(parts ...sharedModel.MessagePart) []sharedModel.ContentBlock {
	content := make([]sharedModel.ContentBlock, 0, len(parts))
	for _, part := range parts {
		if !strings.EqualFold(string(part.Type), string(sharedModel.MessageTypeText)) || part.Content == nil {
			continue
		}
		content = append(content, sharedModel.ContentBlock{Type: "text", Text: *part.Content})
	}
	return content
}

// agentRunToChatRequest converts an AgentRunCreateRequest into a ChatRequest
// it also replays the last conversation messages for full context
// suitable for the agent runtime. The user message becomes the last user turn.
// Provider, model, temperature, max tokens, and stream flag are carried over
// directly. Without max tokens the reply has no limit.
func agentRunToChatRequest(req sharedModel.AgentRunCreateRequest) sharedModel.ChatRequest {
	latestSequence := 0
	messages := make([]sharedModel.AgentMessage, 0, len(req.PrevMessages)+1)

	runsByID := make(map[uuid.UUID]sharedModel.AgentRun, len(req.PrevRuns))
	for _, run := range req.PrevRuns {
		runsByID[run.ID] = run
	}

	day := time.Now().Format(time.DateOnly)
	shown := day
	for _, msg := range req.PrevMessages {
		latestSequence = max(latestSequence, msg.Sequence)
		parts := conversationMessageParts(msg.Content)
		switch msg.Role {
		case sharedModel.RoleUser:
			if content := contentBlocksFromMessageParts(parts...); len(content) > 0 {
				// So "today" in a chat picked up later isn't taken for this one.
				if sent := msg.CreatedAt.Local(); !msg.CreatedAt.IsZero() && sent.Format(time.DateOnly) != shown {
					shown = sent.Format(time.DateOnly)
					content[0].Text = "[Sent on " + sent.Format("Monday, 2 January 2006") + "]\n" + content[0].Text
				}
				messages = append(messages, sharedModel.AgentMessage{
					Sequence:  msg.Sequence,
					Role:      msg.Role,
					Content:   content,
					CreatedAt: msg.CreatedAt,
				})
			}
		case sharedModel.RoleAssistant:
			var calls []runToolCall
			if msg.RunID != nil {
				calls = runToolCalls(runsByID[*msg.RunID])
			}
			messages = append(messages, replayAssistant(msg, parts, calls)...)
		}
	}

	question := req.Message
	if shown != day {
		question = "[Sent today]\n" + question
	}
	messages = append(messages, sharedModel.AgentMessage{
		Sequence: latestSequence + 1,
		Role:     sharedModel.RoleUser,
		Content:  llm.TextBlocks(question),
	})

	metadata := make(map[string]string)
	if req.RunID != nil {
		metadata["runId"] = req.RunID.String()
	}
	if req.ConversationID != nil {
		metadata["conversationId"] = req.ConversationID.String()
	}
	if req.MessageID != nil {
		metadata["messageId"] = req.MessageID.String()
	}
	if traceID, ok := req.Metadata["traceId"].(string); ok && traceID != "" {
		metadata["traceId"] = traceID
	}

	return sharedModel.ChatRequest{
		Provider:    deref(req.ModelProvider),
		Model:       deref(req.ModelName),
		Messages:    messages,
		Temperature: float32(deref(req.Temperature)),
		MaxTokens:   deref(req.MaxTokens),
		Metadata:    metadata,
		Stream:      req.Stream,
	}
}

// deref is what p points at, or the zero value.
func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}
