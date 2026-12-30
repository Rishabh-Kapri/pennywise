package llm

import (
	"cmp"
	"context"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/telemetry"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/otelSDK"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const spanContentLimit = 20_000

// notTraced stands in a trace for bank messages, statements and receipts.
const notTraced = "Not recorded: it holds what a message, statement or receipt says."

func traceable(traced bool, messages []sharedModel.AgentMessage) []sharedModel.AgentMessage {
	if traced {
		return messages
	}
	return []sharedModel.AgentMessage{{
		Role: sharedModel.RoleUser, Content: []sharedModel.ContentBlock{{Type: "text", Text: notTraced}},
	}}
}

// startGeneration opens the span of one model call, with its input on it.
func (o *ObservedLLM) startGeneration(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
	traced bool,
) (context.Context, trace.Span) {
	ctx, span := o.telemetry.TraceStartWithScope(ctx, otelSDK.LLMScope, "chat "+req.Model)
	input, err := telemetry.JSON(observationInput(traceable(traced, req.Messages)), spanContentLimit)
	if err != nil {
		span.RecordError(err)
	}
	span.SetAttributes(
		attribute.String("langfuse.observation.type", "generation"),
		attribute.String("gen_ai.request.model", req.Model),
		attribute.Int("gen_ai.request.max_tokens", req.MaxTokens),
		attribute.Int("gen_ai.request.tool_count", len(req.Tools)),
		attribute.String("gen_ai.prompt", input),
		attribute.String("langfuse.observation.input", input),
	)

	if conversationID != nil && *conversationID != "" {
		span.SetAttributes(attribute.String("langfuse.session.id", *conversationID))
	}
	traceName := "agent.run"
	switch req.ChatType {
	case sharedModel.MemoryChatType:
		traceName = "memory.observe"
	case sharedModel.EmailPredictChatType:
		traceName = "email.predict"
	}
	span.SetAttributes(attribute.String("langfuse.trace.name", traceName))
	if runID := req.Metadata["runId"]; runID != "" {
		span.SetAttributes(attribute.String("langfuse.trace.metadata.run_id", runID))
	}
	if userID, err := utils.UserIDFromContext(ctx); err == nil {
		span.SetAttributes(attribute.String("langfuse.user.id", userID.String()))
	}
	return ctx, span
}

func recordOutput(span trace.Span, text string, calls []sharedModel.ToolCall) {
	output, err := telemetry.JSON(observationOutput(text, calls), spanContentLimit)
	if err != nil {
		span.RecordError(err)
		return
	}
	span.SetAttributes(
		attribute.String("gen_ai.completion", output),
		attribute.String("langfuse.observation.output", output),
	)
}

// recordModel notes the model that answered, which may not be the one asked for.
func recordModel(span trace.Span, requested, answered string) {
	if answered == "" {
		return
	}
	span.SetAttributes(
		attribute.String("gen_ai.response.model", answered),
		attribute.String("langfuse.observation.model.name", answered),
	)
	if answered != requested {
		span.SetName("chat " + answered)
	}
}

func recordUsage(span trace.Span, usage sharedModel.Usage) {
	if usage.Available {
		span.SetAttributes(
			attribute.Int("gen_ai.usage.input_tokens", usage.InputTokens),
			attribute.Int("gen_ai.usage.output_tokens", usage.OutputTokens),
			attribute.Int("gen_ai.usage.total_tokens", usage.TotalTokens),
		)
	}
}

// LLM is the provider-neutral interface all LLM clients must satisfy.
type LLM interface {
	Chat(ctx context.Context, req sharedModel.ChatRequest, conversationID *string) (*sharedModel.ChatResponse, error)
	Stream(ctx context.Context, req sharedModel.ChatRequest, conversationID *string) <-chan sharedModel.StreamChunk
}

// LocalProvider is the Type of a model on the owner's own server.
const LocalProvider = "local"

// ObservedLLM wraps any LLM with OpenTelemetry tracing.
// It holds the TelemetryProvider interface so a no-op provider can be
// substituted safely (avoids nil-dereference on zero-value Telemetry struct).
type ObservedLLM struct {
	Type      string // LocalProvider or cloud
	client    LLM
	telemetry otelSDK.TelemetryProvider
	rules     func(ctx context.Context) *privacy.Session
	window    int
}

func NewObservedLLM(client LLM, tel otelSDK.TelemetryProvider, providerType string) *ObservedLLM {
	return &ObservedLLM{
		Type:      providerType,
		client:    client,
		telemetry: tel,
	}
}

// WithPrivacy sets how the client starts filtering a call. Without it a call
// gets the default: exact amounts, identifiers masked.
func (o *ObservedLLM) WithPrivacy(start func(ctx context.Context) *privacy.Session) *ObservedLLM {
	o.rules = start
	return o
}

// WithContextWindow sets how many tokens the model's prompt and answer may take
// together, for a server that drops what doesn't fit.
func (o *ObservedLLM) WithContextWindow(tokens int) *ObservedLLM {
	o.window = tokens
	return o
}

// ContextWindow is 0 when the provider looks after it.
func (o *ObservedLLM) ContextWindow() int { return o.window }

// Local reports whether the model runs on the owner's own server.
func (o *ObservedLLM) Local() bool { return o.Type == LocalProvider }

// Privacy starts filtering for a call made under ctx.
func (o *ObservedLLM) Privacy(ctx context.Context) *privacy.Session {
	if o.rules == nil {
		return privacy.NewSession(nil, sharedModel.LLMPurposeOther)
	}
	return o.rules(ctx)
}

// Chat masks what the model may not see, calls it, and turns the aliases in
// its answer back. The trace gets what the model got.
func (o *ObservedLLM) Chat(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
) (*sharedModel.ChatResponse, error) {
	session := o.Privacy(ctx)
	req, err := session.Request(req)
	if err != nil {
		return nil, err
	}
	res, err := o.chat(session.WithFilter(ctx), req, conversationID, session.Traced())
	return session.Response(res), err
}

// Stream is Chat for a streamed answer.
func (o *ObservedLLM) Stream(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
) <-chan sharedModel.StreamChunk {
	session := o.Privacy(ctx)
	req, err := session.Request(req)
	if err != nil {
		refused := make(chan sharedModel.StreamChunk, 1)
		refused <- sharedModel.StreamChunk{Type: sharedModel.ChunkEventError, Text: err.Error()}
		close(refused)
		return refused
	}
	return session.Stream(ctx, o.stream(session.WithFilter(ctx), req, conversationID, session.Traced()))
}

func (o *ObservedLLM) chat(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
	traced bool,
) (*sharedModel.ChatResponse, error) {
	ctx, span := o.startGeneration(ctx, req, conversationID, traced)
	defer span.End()

	res, err := o.client.Chat(ctx, req, conversationID)
	if err != nil {
		// Provider errors may quote requests, even when tracing was enabled.
		span.SetStatus(codes.Error, "model call failed")
		return nil, err
	}

	if traced {
		recordOutput(span, contentText(res.Message.Content), res.Message.ToolCalls)
	} else {
		recordOutput(span, notTraced, nil)
	}
	recordModel(span, req.Model, res.Model)
	recordUsage(span, res.Usage)
	span.SetAttributes(
		attribute.String("gen_ai.response.finish_reason", string(res.StopReason)),
		attribute.Int("gen_ai.response.tool_call_count", len(res.Message.ToolCalls)),
	)
	if traced && res.Reasoning != "" {
		span.SetAttributes(attribute.String("langfuse.observation.metadata.reasoning", bounded(res.Reasoning, spanContentLimit)))
	}
	span.SetStatus(codes.Ok, "")

	return res, nil
}

func (o *ObservedLLM) stream(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
	traced bool,
) <-chan sharedModel.StreamChunk {
	ctx, span := o.startGeneration(ctx, req, conversationID, traced)
	logger.Logger(ctx).
		Info("Chatting with agent", "chat_type", req.ChatType, "spanId", span.SpanContext().SpanID(), "model", req.Model)

	upstream := o.client.Stream(ctx, req, conversationID)
	out := make(chan sharedModel.StreamChunk)

	go func() {
		defer close(out)
		defer span.End()
		var output strings.Builder
		var reasoning strings.Builder
		toolCalls := make(streamedToolCalls)
		completed := false
		firstToken := false
		defer func() {
			if !traced {
				return
			}
			if completed || output.Len() > 0 || len(toolCalls) > 0 {
				recordOutput(span, output.String(), toolCalls.ordered())
			}
			if reasoning.Len() > 0 {
				span.SetAttributes(attribute.String("langfuse.observation.metadata.reasoning", reasoning.String()))
			}
		}()
		for chunk := range upstream {
			switch chunk.Type {
			case sharedModel.ChunkEventReasoning:
				// Keep reasoning separate from the answer and first-answer-token timing.
				writeBounded(&reasoning, chunk.Text)
			case sharedModel.ChunkEventText:
				if chunk.Text != "" && !firstToken {
					firstToken = true
					span.SetAttributes(attribute.String(
						"langfuse.observation.completion_start_time",
						time.Now().UTC().Format(time.RFC3339Nano),
					))
				}
				writeBounded(&output, chunk.Text)
			case sharedModel.ChunkEventToolCallStart:
				tool := toolCalls.at(chunk.OutputIndex)
				tool.id = cmp.Or(chunk.ToolCallID, tool.id)
				tool.name = cmp.Or(chunk.ToolName, tool.name)
			case sharedModel.ChunkEventToolCallDelta:
				writeBounded(&toolCalls.at(chunk.OutputIndex).args, chunk.ToolArgsDelta)
			case sharedModel.ChunkEventCompleted:
				completed = true
				recordUsage(span, chunk.Usage)
				recordModel(span, req.Model, chunk.Model)
				span.SetStatus(codes.Ok, "")
			case sharedModel.ChunkEventError:
				span.SetStatus(codes.Error, "model call failed")
			}
			select {
			case out <- chunk:
			case <-ctx.Done():
				return
			}
		}
	}()

	return out
}
