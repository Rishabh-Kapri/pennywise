package llm

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

type observationTestTelemetry struct{ provider *sdktrace.TracerProvider }

func (t observationTestTelemetry) TraceStartWithScope(ctx context.Context, scope, name string) (context.Context, trace.Span) {
	return t.provider.Tracer(scope).Start(ctx, name)
}
func (observationTestTelemetry) Shutdown(context.Context) error { return nil }

type observationTestLLM struct{ chunks []sharedModel.StreamChunk }

func (observationTestLLM) Chat(context.Context, sharedModel.ChatRequest, *string) (*sharedModel.ChatResponse, error) {
	return nil, nil
}
func (l observationTestLLM) Stream(context.Context, sharedModel.ChatRequest, *string) <-chan sharedModel.StreamChunk {
	out := make(chan sharedModel.StreamChunk, len(l.chunks))
	for _, chunk := range l.chunks {
		out <- chunk
	}
	close(out)
	return out
}

func TestObservedStreamRecordsReasoningAndToolOutput(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	defer provider.Shutdown(context.Background())
	client := NewObservedLLM(observationTestLLM{chunks: []sharedModel.StreamChunk{
		{Type: sharedModel.ChunkEventReasoning, Text: "Check the budget."},
		{Type: sharedModel.ChunkEventToolCallStart, OutputIndex: 0, ToolCallID: "call_1", ToolName: "get_budget"},
		{Type: sharedModel.ChunkEventToolCallDelta, OutputIndex: 0, ToolArgsDelta: `{"month":"September"}`},
		{Type: sharedModel.ChunkEventCompleted, Model: "lumo-lite"},
	}}, observationTestTelemetry{provider}, "lumo")
	req := sharedModel.ChatRequest{Model: "lumo-lite", Messages: []sharedModel.AgentMessage{{
		Role: sharedModel.RoleUser, Content: []sharedModel.ContentBlock{{Type: "text", Text: "Show my budget"}},
	}}}
	for range client.Stream(context.Background(), req, nil) {
	}
	spans := exporter.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("got %d spans, want one", len(spans))
	}
	attrs := make(map[attribute.Key]string)
	for _, attr := range spans[0].Attributes {
		attrs[attr.Key] = attr.Value.AsString()
	}
	if attrs["langfuse.observation.type"] != "generation" || attrs["langfuse.observation.metadata.reasoning"] != "Check the budget." {
		t.Fatalf("generation type or reasoning missing: %v", attrs)
	}
	if attrs["langfuse.observation.model.name"] != "lumo-lite" {
		t.Fatalf("actual model = %q", attrs["langfuse.observation.model.name"])
	}
	var input []map[string]any
	if err := json.Unmarshal([]byte(attrs["langfuse.observation.input"]), &input); err != nil || len(input) != 1 || input[0]["content"] != "Show my budget" {
		t.Fatalf("input = %q, error = %v", attrs["langfuse.observation.input"], err)
	}
	var output map[string]any
	err := json.Unmarshal([]byte(attrs["langfuse.observation.output"]), &output)
	calls, ok := output["tool_calls"].([]any)
	if err != nil || output["role"] != "assistant" || !ok || len(calls) != 1 {
		t.Fatalf("output = %q, error = %v", attrs["langfuse.observation.output"], err)
	}
}

type replyLLM struct {
	observationTestLLM
	err error
}

func (l replyLLM) Chat(context.Context, sharedModel.ChatRequest, *string) (*sharedModel.ChatResponse, error) {
	if l.err != nil {
		return nil, l.err
	}
	return &sharedModel.ChatResponse{Model: "m", Reasoning: "secret", Message: sharedModel.AgentMessage{
		Content: []sharedModel.ContentBlock{{Type: "text", Text: "secret"}},
	}}, nil
}

// Traces go to another service, so what a message, statement or receipt says
// stays out of them, whichever model read it.
func TestTracesLeaveOutMessages(t *testing.T) {
	req := sharedModel.ChatRequest{Model: "m", Messages: []sharedModel.AgentMessage{{
		Role: sharedModel.RoleUser, Content: []sharedModel.ContentBlock{{Type: "text", Text: "secret"}},
	}}}
	for purpose, recorded := range map[sharedModel.LLMUsagePurpose]bool{
		sharedModel.LLMPurposePipelineExtract:  false,
		sharedModel.LLMPurposeStatementExtract: false,
		sharedModel.LLMPurposeReceiptRead:      false,
		sharedModel.LLMPurposeAgentTurn:        true,
	} {
		for _, failure := range []error{nil, errors.New("bad request: secret")} {
			exporter := tracetest.NewInMemoryExporter()
			provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
			client := NewObservedLLM(replyLLM{err: failure}, observationTestTelemetry{provider}, "local").
				WithPrivacy(func(context.Context) *privacy.Session { return privacy.NewSession(nil, purpose) })
			_, _ = client.Chat(context.Background(), req, nil)
			raw, err := json.Marshal(exporter.GetSpans())
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(string(raw), "secret"); got != recorded {
				t.Errorf("%s, error %v: recorded = %v", purpose, failure, got)
			}
		}
	}
}
