package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
)

// Langfuse's download keeps only the trace's own fields, so the tools go there.
func TestTraceHoldsWhatEachToolGotAndGave(t *testing.T) {
	exact := privacy.NewSession(sharedModel.LLMPrivacy{
		sharedModel.LLMPrivacyAssistant: {Mode: sharedModel.LLMPrivacyExact},
	}, sharedModel.LLMPurposeAgentTurn)
	call := sharedModel.ToolCall{ID: "1", Name: "get_budget", Arguments: json.RawMessage(`{"month":"2026-04"}`)}
	result := func(text string) sharedModel.ToolResult {
		return sharedModel.ToolResult{ToolCallId: "1", Name: call.Name, Content: llm.TextBlocks(text)}
	}
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	_, span := provider.Tracer("test").Start(t.Context(), "agent.run")
	recordToolResult(span, exact, call, new(result(`{"ready_to_assign_now":1250}`)))
	recordTracedTools(span, []tracedTool{
		traceTool(exact, call, result(`{"ready_to_assign_now":1250}`)),
		traceTool(privacy.Strict(), call, result(`{"ready_to_assign_now":1250}`)),
		traceTool(exact, sharedModel.ToolCall{Name: "find"}, result("query is empty.")),
		traceTool(exact, call, result(`"`+strings.Repeat("x", 9_000)+`"`)),
	})
	span.End()
	attrs := map[attribute.Key]string{}
	for _, a := range exporter.GetSpans()[0].Attributes {
		attrs[a.Key] = a.Value.AsString()
	}
	require.JSONEq(t, `{"ready_to_assign_now":1250}`, attrs["langfuse.observation.output"], "without the envelope")

	var tools []struct {
		Tool          string
		Input, Output json.RawMessage
	}
	require.NoError(t, json.Unmarshal([]byte(attrs["langfuse.trace.metadata.tools"]), &tools))
	require.Len(t, tools, 4)
	require.JSONEq(t, `{"month":"2026-04"}`, string(tools[0].Input))
	require.JSONEq(t, `{"ready_to_assign_now":1250}`, string(tools[0].Output))
	require.NotContains(t, string(tools[1].Output), "1250", "the model's privacy setting holds here too")
	require.JSONEq(t, `"query is empty."`, string(tools[2].Output))
	require.Less(t, len(tools[3].Output), 2_100)
	require.Contains(t, string(tools[3].Output), "truncated")
}
