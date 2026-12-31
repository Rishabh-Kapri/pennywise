package otelSDK

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// Langfuse receives only AI spans. Make the agent's or the job's entry point the
// root there, since what started it is exported only to the primary backend.
type langfuseRootSpan struct{ sdktrace.ReadOnlySpan }

func (langfuseRootSpan) Parent() trace.SpanContext { return trace.SpanContext{} }

// entrySpan reports whether span starts a trace, and whether it is a job that
// asked no model anything.
func entrySpan(span sdktrace.ReadOnlySpan) (entry, idle bool) {
	if span.InstrumentationScope().Name != AgentScope {
		return false, false
	}
	for _, attr := range span.Attributes() {
		switch attr.Key {
		case attribute.Key("langfuse.observation.type"):
			kind := attr.Value.AsString()
			entry = kind == "agent" || kind == JobObservation
		case attribute.Key(ModelCallsKey):
			idle = attr.Value.AsInt64() == 0
		}
	}
	return entry, idle
}

// langfuseAIExporter limits only the Langfuse destination to AI spans.
// The primary exporter still receives the complete trace.
type langfuseAIExporter struct {
	next sdktrace.SpanExporter
}

func (e langfuseAIExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	aiSpans := make([]sdktrace.ReadOnlySpan, 0, len(spans))
	for _, span := range spans {
		switch span.InstrumentationScope().Name {
		case AgentScope, LLMScope:
			entry, idle := entrySpan(span)
			if idle {
				continue
			}
			if entry {
				span = langfuseRootSpan{ReadOnlySpan: span}
			}
			aiSpans = append(aiSpans, span)
		}
	}
	if len(aiSpans) == 0 {
		return nil
	}
	return e.next.ExportSpans(ctx, aiSpans)
}

func (e langfuseAIExporter) Shutdown(ctx context.Context) error {
	return e.next.Shutdown(ctx)
}
