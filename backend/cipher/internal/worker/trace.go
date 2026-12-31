package worker

import (
	"context"
	"encoding/json"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/telemetry"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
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
		ctx, span := tel.TraceStartWithScope(ctx, otelSDK.AgentScope, j.Type)
		defer span.End()
		ctx, traced := telemetry.WithJob(ctx, j.Type)
		span.SetAttributes(
			attribute.String("langfuse.observation.type", otelSDK.JobObservation),
			attribute.String("langfuse.trace.name", j.Type),
			attribute.String("langfuse.session.id", root.String()),
			attribute.String("langfuse.trace.metadata.job_id", j.ID.String()),
			attribute.String("langfuse.trace.metadata.job_type", j.Type),
			attribute.Int("langfuse.trace.metadata.attempt", j.Attempt),
			attribute.Int("langfuse.trace.metadata.max_attempts", j.MaxAttempts),
		)
		if j.BudgetID != nil {
			span.SetAttributes(attribute.String("langfuse.trace.metadata.budget_id", j.BudgetID.String()))
		}
		if run, ok := llmusage.AgentRunFrom(ctx); ok {
			span.SetAttributes(attribute.String("langfuse.trace.metadata.run_id", run.String()))
		}

		out, err := h(ctx, j)

		span.SetAttributes(attribute.Int(otelSDK.ModelCallsKey, traced.Calls()))
		if err != nil {
			span.SetStatus(codes.Error, telemetry.FailureReason(err))
		} else {
			span.SetStatus(codes.Ok, "")
		}
		return out, err
	}
}
