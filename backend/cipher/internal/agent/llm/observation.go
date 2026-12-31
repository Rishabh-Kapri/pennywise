package llm

import (
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func contentText(blocks []sharedModel.ContentBlock) string {
	parts := make([]string, 0, len(blocks))
	for _, block := range blocks {
		if block.Text != "" {
			parts = append(parts, block.Text)
		}
	}
	return strings.Join(parts, "\n\n")
}

func observationToolCalls(calls []sharedModel.ToolCall) []map[string]any {
	out := make([]map[string]any, 0, len(calls))
	for _, call := range calls {
		out = append(out, map[string]any{
			"id":   call.ID,
			"type": "function",
			"function": map[string]string{
				"name":      call.Name,
				"arguments": string(call.Arguments),
			},
		})
	}
	return out
}

func observationInput(messages []sharedModel.AgentMessage) []map[string]any {
	out := make([]map[string]any, 0, len(messages))
	for _, msg := range messages {
		if msg.ToolResult != nil {
			out = append(out, map[string]any{
				"role": "tool", "tool_call_id": msg.ToolResult.ToolCallId,
				"content": contentText(msg.ToolResult.Content),
			})
			continue
		}
		item := map[string]any{"role": string(msg.Role), "content": contentText(msg.Content)}
		if len(msg.Images) > 0 {
			item["images"] = len(msg.Images) // too big to put in a span
		}
		if len(msg.ToolCalls) > 0 {
			item["tool_calls"] = observationToolCalls(msg.ToolCalls)
		}
		out = append(out, item)
	}
	return out
}

func observationOutput(text string, calls []sharedModel.ToolCall) any {
	if len(calls) == 0 {
		return text
	}
	return map[string]any{
		"role": "assistant", "content": text,
		"tool_calls": observationToolCalls(calls),
	}
}

// bounded cuts value to limit bytes without splitting a character.
func bounded(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	value = value[:limit]
	for !utf8.ValidString(value) {
		value = value[:len(value)-1]
	}
	return value
}

func writeBounded(builder *strings.Builder, value string) {
	if remaining := spanContentLimit - builder.Len(); remaining > 0 {
		builder.WriteString(bounded(value, remaining))
	}
}

type streamedToolCall struct {
	id   string
	name string
	args strings.Builder
}

// streamedToolCalls holds the calls of a streamed answer by output index.
type streamedToolCalls map[int]*streamedToolCall

func (s streamedToolCalls) at(index int) *streamedToolCall {
	if s[index] == nil {
		s[index] = &streamedToolCall{}
	}
	return s[index]
}

func (s streamedToolCalls) ordered() []sharedModel.ToolCall {
	calls := make([]sharedModel.ToolCall, 0, len(s))
	for _, index := range slices.Sorted(maps.Keys(s)) {
		tool := s[index]
		calls = append(calls, sharedModel.ToolCall{
			ID: tool.id, Name: tool.name, Arguments: []byte(tool.args.String()),
		})
	}
	return calls
}
