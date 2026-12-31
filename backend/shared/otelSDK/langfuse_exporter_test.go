package otelSDK

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestLangfuseExporterMakesAgentTheRoot(t *testing.T) {
	sink := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(langfuseAIExporter{next: sink}))
	defer provider.Shutdown(context.Background())

	ctx, httpSpan := provider.Tracer("http").Start(context.Background(), "POST /api/agent/runs")
	ctx, agentSpan := provider.Tracer(AgentScope).Start(ctx, "agent.run")
	agentID := agentSpan.SpanContext().SpanID()
	agentSpan.SetAttributes(
		attribute.String("langfuse.observation.type", "agent"),
		attribute.String("langfuse.observation.input", `"question"`),
		attribute.String("langfuse.observation.output", `"answer"`),
	)
	_, llmSpan := provider.Tracer(LLMScope).Start(ctx, "chat lumo-lite")
	llmSpan.End()
	_, toolSpan := provider.Tracer(AgentScope).Start(ctx, "execute_tool lookup")
	toolSpan.SetAttributes(attribute.String("langfuse.observation.type", "tool"))
	toolSpan.End()
	agentSpan.End()
	httpSpan.End()

	spans := sink.GetSpans()
	require.Lenf(t, spans, 3, "exported %d spans, want agent, LLM, and tool", len(spans))
	for _, span := range spans {
		switch span.Name {
		case "agent.run":
			if span.Parent.IsValid() {
				t.Fatalf("agent parent %s should be absent in Langfuse", span.Parent.SpanID())
			}
			var input, output bool
			for _, attr := range span.Attributes {
				input = input || attr.Key == "langfuse.observation.input"
				output = output || attr.Key == "langfuse.observation.output"
			}
			if !input || !output {
				t.Fatal("agent input or output was dropped")
			}
		case "chat lumo-lite", "execute_tool lookup":
			if span.Parent.SpanID() != agentID {
				t.Fatalf("%s parent = %s, want agent %s", span.Name, span.Parent.SpanID(), agentID)
			}
		default:
			t.Fatalf("unexpected exported span %q", span.Name)
		}
	}
}

func TestLangfuseExporterKeepsJobsThatAskedAModel(t *testing.T) {
	sink := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(langfuseAIExporter{next: sink}))
	defer provider.Shutdown(context.Background())
	for name, calls := range map[string]int{"receipt.read": 1, "message.predict": 0} {
		parent, outer := provider.Tracer("worker").Start(context.Background(), "claim")
		_, span := provider.Tracer(AgentScope).Start(parent, name)
		span.SetAttributes(attribute.String("langfuse.observation.type", JobObservation), attribute.Int(ModelCallsKey, calls))
		span.End()
		outer.End()
	}
	spans := sink.GetSpans()
	require.Len(t, spans, 1)
	require.Equal(t, "receipt.read", spans[0].Name)
	require.False(t, spans[0].Parent.IsValid())
}
