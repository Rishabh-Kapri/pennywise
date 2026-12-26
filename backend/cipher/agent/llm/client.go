package llm

import (
	"context"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/agent/telemetry"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/otelSDK"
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

func recordLLMContext(ctx context.Context, span trace.Span, req sharedModel.ChatRequest, conversationID *string) {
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

// ObservedLLM wraps any LLM with OpenTelemetry tracing.
// It holds the TelemetryProvider interface so a no-op provider can be
// substituted safely (avoids nil-dereference on zero-value Telemetry struct).
type ObservedLLM struct {
	Type      string // local | cloud
	client    LLM
	telemetry otelSDK.TelemetryProvider
	rules     func(ctx context.Context) *privacy.Session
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
	res, err := o.chat(ctx, req, conversationID, session.Traced())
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
	return session.Stream(ctx, o.stream(ctx, req, conversationID, session.Traced()))
}

func (o *ObservedLLM) chat(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
	traced bool,
) (*sharedModel.ChatResponse, error) {
	ctx, span := o.telemetry.TraceStartWithScope(ctx, otelSDK.LLMScope, "chat "+req.Model)
	defer span.End()

	serializedMessages, marshalErr := telemetry.JSON(observationInput(traceable(traced, req.Messages)), spanContentLimit)
	if marshalErr != nil {
		span.RecordError(marshalErr)
	}

	recordLLMContext(ctx, span, req, conversationID)

	span.SetAttributes(
		attribute.String("langfuse.observation.type", "generation"),
		attribute.String("gen_ai.request.model", req.Model),
		attribute.Int("gen_ai.request.max_tokens", req.MaxTokens),
		attribute.Int("gen_ai.request.tool_count", len(req.Tools)),
		attribute.String("gen_ai.prompt", serializedMessages),
		attribute.String("langfuse.observation.input", serializedMessages),
	)

	res, err := o.client.Chat(ctx, req, conversationID)
	if err != nil && !traced {
		// A provider's error can quote the request.
		span.SetStatus(codes.Error, "model call failed")
		return nil, err
	}
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}

	output, reasoning := observationOutput(contentText(res.Message.Content), res.Message.ToolCalls), res.Reasoning
	if !traced {
		output, reasoning = notTraced, ""
	}
	serializedMessage, marshalErr := telemetry.JSON(output, spanContentLimit)
	if marshalErr != nil {
		span.RecordError(marshalErr)
	}

	span.SetAttributes(
		attribute.String("gen_ai.completion", serializedMessage),
		attribute.String("langfuse.observation.output", serializedMessage),
		attribute.String("gen_ai.response.model", res.Model),
		attribute.String("gen_ai.response.finish_reason", string(res.StopReason)),
		attribute.Int("gen_ai.response.tool_call_count", len(res.Message.ToolCalls)),
	)
	if res.Model != "" {
		span.SetAttributes(attribute.String("langfuse.observation.model.name", res.Model))
	}
	if reasoning != "" {
		span.SetAttributes(attribute.String("langfuse.observation.metadata.reasoning", boundedText(reasoning)))
	}
	if res.Model != "" && res.Model != req.Model {
		span.SetName("chat " + res.Model)
	}
	recordUsage(span, res.Usage)

	span.SetStatus(codes.Ok, "")

	return res, nil
}

func (o *ObservedLLM) stream(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
	traced bool,
) <-chan sharedModel.StreamChunk {
	ctx, span := o.telemetry.TraceStartWithScope(ctx, otelSDK.LLMScope, "chat "+req.Model)

	serializedMessages, marshalErr := telemetry.JSON(observationInput(traceable(traced, req.Messages)), spanContentLimit)
	if marshalErr != nil {
		span.RecordError(marshalErr)
	}

	logger.Logger(ctx).
		Info("Chatting with agent", "chat_type", req.ChatType, "spanId", span.SpanContext().SpanID(), "model", req.Model)

	recordLLMContext(ctx, span, req, conversationID)
	span.SetAttributes(
		attribute.String("langfuse.observation.type", "generation"),
		attribute.String("gen_ai.request.model", req.Model),
		attribute.Int("gen_ai.request.max_tokens", req.MaxTokens),
		attribute.Int("gen_ai.request.tool_count", len(req.Tools)),
		attribute.String("gen_ai.prompt", serializedMessages),
		attribute.String("langfuse.observation.input", serializedMessages),
	)

	upstream := o.client.Stream(ctx, req, conversationID)
	out := make(chan sharedModel.StreamChunk)

	go func() {
		defer close(out)
		defer span.End()
		var output strings.Builder
		var reasoning strings.Builder
		toolCalls := make(map[int]*streamedToolCall)
		completed := false
		firstToken := false
		defer func() {
			if !traced {
				return
			}
			if completed || output.Len() > 0 || len(toolCalls) > 0 {
				serializedOutput, err := telemetry.JSON(
					observationOutput(output.String(), orderedStreamToolCalls(toolCalls)),
					spanContentLimit,
				)
				if err != nil {
					span.RecordError(err)
				} else {
					span.SetAttributes(
						attribute.String("langfuse.observation.output", serializedOutput),
						attribute.String("gen_ai.completion", serializedOutput),
					)
				}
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
				if chunk.Text != "" {
					if !firstToken {
						span.SetAttributes(
							attribute.String(
								"langfuse.observation.completion_start_time",
								time.Now().UTC().Format(time.RFC3339Nano),
							),
						)
						firstToken = true
					}
					writeBounded(&output, chunk.Text)
				}
			case sharedModel.ChunkEventToolCallStart:
				tool := toolCalls[chunk.OutputIndex]
				if tool == nil {
					tool = &streamedToolCall{}
					toolCalls[chunk.OutputIndex] = tool
				}
				if chunk.ToolCallID != "" {
					tool.id = chunk.ToolCallID
				}
				if chunk.ToolName != "" {
					tool.name = chunk.ToolName
				}
			case sharedModel.ChunkEventToolCallDelta:
				tool := toolCalls[chunk.OutputIndex]
				if tool == nil {
					tool = &streamedToolCall{}
					toolCalls[chunk.OutputIndex] = tool
				}
				writeBounded(&tool.args, chunk.ToolArgsDelta)
			case sharedModel.ChunkEventCompleted:
				completed = true
				recordUsage(span, chunk.Usage)
				if chunk.Model != "" {
					span.SetAttributes(
						attribute.String("gen_ai.response.model", chunk.Model),
						attribute.String("langfuse.observation.model.name", chunk.Model),
					)
					if chunk.Model != req.Model {
						span.SetName("chat " + chunk.Model)
					}
				}
				span.SetStatus(codes.Ok, "")
			case sharedModel.ChunkEventError:
				if !traced {
					span.SetStatus(codes.Error, "model call failed")
					break
				}
				span.SetAttributes(attribute.String("gen_ai.stream.error", chunk.Text))
				span.SetStatus(codes.Error, chunk.Text)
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
