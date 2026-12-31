package llm

import (
	"cmp"
	"context"
	"encoding/json"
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
)

const (
	spanContentLimit = 20_000
	// recordedTextLimit is for a Langfuse that gets everything.
	recordedTextLimit = 150_000
)

// notTraced explains the sizes a trace has in place of bank messages,
// statements and receipts.
const notTraced = "Text left out: it holds what a message, statement or receipt says."

// requestShape describes a request without what it says.
func requestShape(req sharedModel.ChatRequest) map[string]any {
	instructions, content, images := 0, 0, 0
	for _, m := range req.Messages {
		images += len(m.Images)
		for _, block := range m.Content {
			if m.Role == sharedModel.RoleSystem {
				instructions += len(block.Text)
			} else {
				content += len(block.Text)
			}
		}
	}
	return map[string]any{
		"note": notTraced, "messages": len(req.Messages), "instruction_characters": instructions,
		"content_characters": content, "images": images, "json_answer": req.Format != nil,
	}
}

func answerShape(res *sharedModel.ChatResponse) map[string]any {
	text := contentText(res.Message.Content)
	return map[string]any{
		"note": notTraced, "characters": len(text), "valid_json": json.Valid([]byte(strings.TrimSpace(text))),
		"reasoning_characters": len(res.Reasoning), "tool_calls": len(res.Message.ToolCalls),
	}
}

// traceName is what a call's trace is called when it is not part of a job.
func traceName(req sharedModel.ChatRequest, purpose sharedModel.LLMUsagePurpose) string {
	switch {
	case req.ChatType == sharedModel.MemoryChatType:
		return "memory.observe"
	case req.ChatType == sharedModel.EmailPredictChatType:
		return "email.predict"
	case purpose == sharedModel.LLMPurposeAgentTurn:
		return "agent.run"
	}
	return string(purpose)
}

// startGeneration opens the span of one model call, with its input on it.
func (o *ObservedLLM) startGeneration(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
	session *privacy.Session,
) (context.Context, *telemetry.Call) {
	purpose := session.Purpose()
	ctx, started := o.telemetry.TraceStartWithScope(ctx, otelSDK.LLMScope, spanName(purpose, req.Model))
	span := telemetry.NewCall(ctx, started, traceName(req, purpose), string(purpose), req.Model)
	var sent any = requestShape(req)
	if o.traced(session) {
		sent = observationInput(req.Messages)
	}
	input, err := telemetry.JSON(sent, o.textLimit())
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
		attribute.String("langfuse.observation.metadata.purpose", string(purpose)),
		attribute.String("langfuse.observation.metadata.provider", req.Provider),
		attribute.String("langfuse.observation.metadata.runs_on", cmp.Or(o.Type, "unknown")),
		attribute.String("langfuse.observation.metadata.privacy", string(privacy.FilterFrom(ctx))),
	)
	if o.recordText() {
		span.Said(true, input)
		if format, err := json.Marshal(req.Format); err == nil && req.Format != nil {
			span.SetAttributes(attribute.String("langfuse.observation.metadata.answer_schema", string(format)))
		}
	}
	if req.ReasoningEffort != "" {
		span.SetAttributes(attribute.String("langfuse.observation.metadata.reasoning_effort", string(req.ReasoningEffort)))
	}

	if conversationID != nil && *conversationID != "" {
		span.SetAttributes(attribute.String("langfuse.session.id", *conversationID))
	}
	if runID := req.Metadata["runId"]; runID != "" {
		span.SetAttributes(attribute.String("langfuse.trace.metadata.run_id", runID))
	}
	if userID, err := utils.UserIDFromContext(ctx); err == nil {
		span.SetAttributes(attribute.String("langfuse.user.id", userID.String()))
	}
	return ctx, span
}

// spanName says what a call was for, as well as which model it went to.
func spanName(purpose sharedModel.LLMUsagePurpose, model string) string {
	if purpose == sharedModel.LLMPurposeAgentTurn {
		return "chat " + model
	}
	return string(purpose) + " " + model
}

func (o *ObservedLLM) recordOutput(span *telemetry.Call, answer any) {
	output, err := telemetry.JSON(answer, o.textLimit())
	if err != nil {
		span.RecordError(err)
		return
	}
	if o.recordText() {
		span.Said(false, output)
	}
	span.SetAttributes(
		attribute.String("gen_ai.completion", output),
		attribute.String("langfuse.observation.output", output),
	)
}

// recordModel notes the model that answered, which may not be the one asked for.
func recordModel(span *telemetry.Call, purpose sharedModel.LLMUsagePurpose, requested, answered string) {
	if answered == "" {
		return
	}
	span.Answered(answered)
	span.SetAttributes(
		attribute.String("gen_ai.response.model", answered),
		attribute.String("langfuse.observation.model.name", answered),
	)
	if answered != requested {
		span.SetName(spanName(purpose, answered))
	}
}

func (o *ObservedLLM) recordUsage(span *telemetry.Call, usage sharedModel.Usage) {
	if usage.Cost == nil && o.Local() {
		usage.Cost = new(0.0)
	}
	span.Cost(usage.Cost)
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

// recordText: the trace may hold any text, not just the assistant's.
func (o *ObservedLLM) recordText() bool { return otelSDK.RecordsText(o.telemetry) }

func (o *ObservedLLM) traced(session *privacy.Session) bool {
	return session.Traced() || o.recordText()
}

func (o *ObservedLLM) textLimit() int {
	if o.recordText() {
		return recordedTextLimit
	}
	return spanContentLimit
}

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
	res, err := o.chat(session.WithFilter(ctx), req, conversationID, session)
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
	return session.Stream(ctx, o.stream(session.WithFilter(ctx), req, conversationID, session))
}

func (o *ObservedLLM) chat(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
	session *privacy.Session,
) (*sharedModel.ChatResponse, error) {
	traced := o.traced(session)
	ctx, span := o.startGeneration(ctx, req, conversationID, session)
	defer span.Done()

	res, err := o.client.Chat(ctx, req, conversationID)
	if err != nil {
		// Provider errors may quote requests, even when tracing was enabled.
		span.Failed(telemetry.Reason(err, o.recordText()))
		return nil, err
	}

	if traced {
		o.recordOutput(span, observationOutput(contentText(res.Message.Content), res.Message.ToolCalls))
	} else {
		o.recordOutput(span, answerShape(res))
	}
	recordModel(span, session.Purpose(), req.Model, res.Model)
	o.recordUsage(span, res.Usage)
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
	session *privacy.Session,
) <-chan sharedModel.StreamChunk {
	traced := o.traced(session)
	ctx, span := o.startGeneration(ctx, req, conversationID, session)
	logger.Logger(ctx).
		Info("Chatting with agent", "chat_type", req.ChatType, "spanId", span.SpanContext().SpanID(), "model", req.Model)

	upstream := o.client.Stream(ctx, req, conversationID)
	out := make(chan sharedModel.StreamChunk)

	go func() {
		defer close(out)
		defer span.Done()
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
				o.recordOutput(span, observationOutput(output.String(), toolCalls.ordered()))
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
				o.recordUsage(span, chunk.Usage)
				recordModel(span, session.Purpose(), req.Model, chunk.Model)
				span.SetStatus(codes.Ok, "")
			case sharedModel.ChunkEventError:
				reason := "model call failed"
				if o.recordText() && chunk.Text != "" {
					reason = chunk.Text
				}
				span.Failed(reason)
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
