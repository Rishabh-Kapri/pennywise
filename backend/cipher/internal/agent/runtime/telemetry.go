package agent

import (
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/telemetry"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/tools"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func setSpanError(span trace.Span, err error) {
	// The provider or tool may echo private input in its error.
	span.SetAttributes(attribute.Int("error.status", errs.StatusOf(err)))
	span.SetStatus(codes.Error, "agent operation failed")
}

func setSpanJSON(span trace.Span, key string, value any) {
	serialized, err := telemetry.JSON(value, agentSpanContentLimit)
	if err != nil {
		span.RecordError(err)
		return
	}

	span.SetAttributes(attribute.String(key, serialized))
}

func recordToolRequest(span trace.Span, session *privacy.Session, toolCall sharedModel.ToolCall, tool tools.Tool) {
	span.SetAttributes(
		attribute.String("langfuse.observation.type", "tool"),
		attribute.String("gen_ai.tool.name", toolCall.Name),
		attribute.String("gen_ai.tool.type", "function"),
		attribute.String("gen_ai.tool.description", tool.Definition().Description),
		attribute.String("tool.call_id", toolCall.ID),
	)
	toolCall = session.ToolCall(toolCall)
	setSpanJSON(span, "tool.arguments", toolCall.Arguments)
	setSpanJSON(span, "langfuse.observation.input", toolCall.Arguments)
}

func recordToolResult(
	span trace.Span,
	session *privacy.Session,
	toolCall sharedModel.ToolCall,
	toolResult *sharedModel.ToolResult,
) {
	setSpanJSON(span, "langfuse.observation.output", tracedResult(session, toolCall, *toolResult))
	span.SetStatus(codes.Ok, "")
}

// tracedResult is what a tool gave the model, without the envelope around it.
func tracedResult(session *privacy.Session, call sharedModel.ToolCall, result sharedModel.ToolResult) any {
	text := messageContentText(session.ToolResult(call, result).Content)
	if json.Valid([]byte(text)) {
		return json.RawMessage(text)
	}
	return text
}

// tracedTool is one tool call in the trace's own metadata. Langfuse's download
// of a trace leaves out what each step received and gave, but keeps this.
type tracedTool struct {
	Tool   string `json:"tool"`
	Input  any    `json:"input,omitempty"`
	Output any    `json:"output"`
}

// tracedToolLimit keeps one large answer from pushing out the other calls.
const tracedToolLimit = 2_000

func traceTool(session *privacy.Session, call sharedModel.ToolCall, result sharedModel.ToolResult) tracedTool {
	bounded := func(value any) any {
		text, err := telemetry.JSON(value, tracedToolLimit)
		if err != nil {
			return "not recorded"
		}
		return json.RawMessage(text)
	}
	out := tracedTool{Tool: call.Name, Output: bounded(tracedResult(session, call, result))}
	if args := session.ToolCall(call).Arguments; len(args) > 0 {
		out.Input = bounded(args)
	}
	return out
}

func recordTracedTools(span trace.Span, tools []tracedTool) {
	if len(tools) > 0 {
		setSpanJSON(span, "langfuse.trace.metadata.tools", tools)
	}
}

func recordAgentRunStart(
	span trace.Span, session *privacy.Session, req sharedModel.ChatRequest, maxTurns int, maxToolCalls int,
) {
	span.SetAttributes(
		attribute.String("agent.model", req.Model),
		attribute.Int("agent.initial_message_count", len(req.Messages)),
		attribute.Int("agent.tool_count", len(req.Tools)),
		attribute.Int("agent.max_turns", maxTurns),
		attribute.Int("agent.max_tool_calls", maxToolCalls),
	)
	input := ""
	for i := len(req.Messages) - 1; i >= 0; i-- {
		if req.Messages[i].Role == sharedModel.RoleUser {
			input = session.Text(messageContentText(req.Messages[i].Content))
			break
		}
	}
	setSpanJSON(span, "agent.input", input)
	setSpanJSON(span, "langfuse.observation.input", input)
	setSpanJSON(span, "langfuse.trace.input", input)
}

func recordAgentTurn(span trace.Span, turnCount int, messageCount int, totalToolCalls int) {
	span.SetAttributes(
		attribute.Int("agent.turn_count", turnCount),
		attribute.Int("agent.total_tool_calls", totalToolCalls),
	)
	span.AddEvent("agent.turn.started", trace.WithAttributes(
		attribute.Int("agent.turn", turnCount),
		attribute.Int("agent.message_count", messageCount),
	))
}

func recordToolCallsRequested(span trace.Span, turnCount int, toolCallCount int) {
	span.AddEvent("agent.tool_calls.requested", trace.WithAttributes(
		attribute.Int("agent.turn", turnCount),
		attribute.Int("tool.call_count", toolCallCount),
	))
}

func recordAgentSuccess(
	span trace.Span, session *privacy.Session, res *sharedModel.ChatResponse, turnCount int, totalToolCalls int,
) {
	output := session.Text(messageContentText(res.Message.Content))
	setSpanJSON(span, "agent.output", output)
	setSpanJSON(span, "langfuse.observation.output", output)
	setSpanJSON(span, "langfuse.trace.output", output)
	span.SetAttributes(
		attribute.Int("agent.final_turn_count", turnCount),
		attribute.Int("agent.final_tool_call_count", totalToolCalls),
	)
	span.SetStatus(codes.Ok, "")
}

func recordAgentReasoning(span trace.Span, session *privacy.Session, parts []sharedModel.MessagePart) {
	var sections []string
	for _, part := range parts {
		if part.Type == sharedModel.MessageTypeReasoning && part.Content != nil && *part.Content != "" {
			sections = append(sections, *part.Content)
		}
	}
	if len(sections) == 0 {
		return
	}
	reasoning := session.Text(strings.Join(sections, "\n\n"))
	if len(reasoning) > agentSpanContentLimit {
		reasoning = reasoning[:agentSpanContentLimit]
		for !utf8.ValidString(reasoning) {
			reasoning = reasoning[:len(reasoning)-1]
		}
	}
	span.SetAttributes(attribute.String("langfuse.observation.metadata.reasoning", reasoning))
}
