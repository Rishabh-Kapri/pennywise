package worker

import (
	"context"
	"encoding/json"
	"slices"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/telemetry"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/otelSDK"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// withTrace makes one attempt at a job one trace, named after its type, with
// its model calls inside. Jobs that came from the same thing (one email's
// steps) share a session. Use it inside withAgentRun, for the run's ID.
func withTrace(tel otelSDK.TelemetryProvider, h jobrunner.HandlerFunc) jobrunner.HandlerFunc {
	if tel == nil {
		return h
	}
	return func(ctx context.Context, j *job.Job) (json.RawMessage, error) {
		root := j.ID
		if j.RootJobID != nil {
			root = *j.RootJobID
		}
		details := []attribute.KeyValue{
			attribute.String("langfuse.session.id", root.String()),
			attribute.String("langfuse.trace.metadata.job_id", j.ID.String()),
			attribute.String("langfuse.trace.metadata.job_type", j.Type),
			attribute.Int("langfuse.trace.metadata.attempt", j.Attempt),
			attribute.Int("langfuse.trace.metadata.max_attempts", j.MaxAttempts),
		}
		if j.BudgetID != nil {
			details = append(details, attribute.String("langfuse.trace.metadata.budget_id", j.BudgetID.String()))
		}
		if run, ok := llmusage.AgentRunFrom(ctx); ok {
			details = append(details, attribute.String("langfuse.trace.metadata.run_id", run.String()))
		}
		input := map[string]any{"job": j.Type, "job_id": j.ID, "attempt": j.Attempt, "queued_at": j.CreatedAt}
		record := otelSDK.RecordsText(tel)
		// A statement's payload is its file and a sealed password.
		if record && j.Type != model.JobTypeStatementExtract && json.Valid(j.Payload) {
			input["payload"] = json.RawMessage(j.Payload)
		}
		if text, err := telemetry.JSON(input, jobSummaryLimit); err == nil {
			details = append(details, attribute.String("langfuse.trace.input", text), attribute.String("langfuse.observation.input", text))
		}
		ctx, span := tel.TraceStartWithScope(ctx, otelSDK.AgentScope, j.Type)
		defer span.End()
		ctx, traced := telemetry.WithJob(ctx, j.Type, traceDetails(details)...)
		span.SetAttributes(details...)
		span.SetAttributes(attribute.String("langfuse.trace.name", j.Type), attribute.String("langfuse.observation.type", otelSDK.JobObservation))

		out, err := h(ctx, j)

		steps := traced.Steps()
		span.SetAttributes(attribute.Int(otelSDK.ModelCallsKey, len(steps)))
		output := map[string]any{"status": "completed", "model_calls": steps}
		if record && json.Valid(out) {
			output["result"] = out // it can hold what a message says
		}
		if err != nil {
			reason := telemetry.Reason(err, record)
			output["status"], output["reason"] = "failed", reason
			span.SetStatus(codes.Error, reason)
		} else {
			span.SetStatus(codes.Ok, "")
		}
		if text, jsonErr := telemetry.JSON(output, jobOutputLimit); jsonErr == nil {
			span.SetAttributes(attribute.String("langfuse.trace.output", text), attribute.String("langfuse.observation.output", text))
		}
		return out, err
	}
}

const (
	// jobSummaryLimit bounds a job's input, which each of its calls carries.
	jobSummaryLimit = 20_000
	// jobOutputLimit bounds its output, which can hold all its calls' text.
	jobOutputLimit = 300_000
)

// traceDetails are the details that describe the trace, not the job's own span.
func traceDetails(details []attribute.KeyValue) []attribute.KeyValue {
	return slices.DeleteFunc(slices.Clone(details), func(a attribute.KeyValue) bool {
		return a.Key == "langfuse.observation.input"
	})
}
