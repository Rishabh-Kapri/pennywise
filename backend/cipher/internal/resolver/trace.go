package resolver

import (
	"cmp"
	"context"

	"go.opentelemetry.io/otel/attribute"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/decisions"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/telemetry"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/client"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/otelSDK"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
)

// callTracer traces the calls that aren't chats: sizes only, never the text.
type callTracer struct {
	tel      otelSDK.TelemetryProvider
	provider string
	local    bool
}

func (r *resolver) tracer(m sharedModel.UserLLMModel) callTracer {
	return callTracer{tel: r.tel, provider: string(m.Provider), local: m.Local()}
}

func (t callTracer) start(
	ctx context.Context, kind string, purpose sharedModel.LLMUsagePurpose, model string, sizes map[string]any,
) (context.Context, *telemetry.Call) {
	ctx, span := t.tel.TraceStartWithScope(ctx, otelSDK.LLMScope, string(purpose)+" "+model)
	call := telemetry.NewCall(ctx, span, string(purpose), string(purpose), model)
	place := "cloud"
	if t.local {
		place = "local"
	}
	call.SetAttributes(
		attribute.String("langfuse.observation.type", kind),
		attribute.String("langfuse.observation.model.name", model),
		attribute.String("langfuse.observation.metadata.purpose", string(purpose)),
		attribute.String("langfuse.observation.metadata.provider", t.provider),
		attribute.String("langfuse.observation.metadata.runs_on", place),
		attribute.String("langfuse.observation.metadata.privacy", string(privacy.FilterFrom(ctx))),
	)
	if text, err := telemetry.JSON(sizes, 1000); err == nil {
		call.SetAttributes(attribute.String("langfuse.observation.input", text))
	}
	return ctx, call
}

func (t callTracer) finish(call *telemetry.Call, cost *float64, sizes map[string]any, err error) {
	defer call.Done()
	if cost == nil && t.local {
		cost = new(0.0)
	}
	call.Cost(cost)
	if err != nil {
		call.Failed(telemetry.FailureReason(err))
		return
	}
	if text, err := telemetry.JSON(sizes, 1000); err == nil {
		call.SetAttributes(attribute.String("langfuse.observation.output", text))
	}
}

type tracedEmbedder struct {
	inner client.Embedder
	trace callTracer
}

func (e tracedEmbedder) Embed(ctx context.Context, model, text string) ([]float64, error) {
	ctx, call := e.trace.start(ctx, "embedding", sharedModel.LLMPurposeEmbedding, model, map[string]any{"characters": len(text)})
	vector, err := e.inner.Embed(ctx, model, text)
	e.trace.finish(call, nil, map[string]any{"dimensions": len(vector)}, err)
	return vector, err
}

type tracedDecisions struct {
	inner decisions.Decisions
	trace callTracer
}

func (d tracedDecisions) Ask(ctx context.Context, req sharedModel.DecisionRequest) (*sharedModel.DecisionResponse, error) {
	purpose := llmusage.PurposeFrom(ctx, sharedModel.LLMPurposeDecision)
	ctx, call := d.trace.start(ctx, "generation", purpose, req.Model, map[string]any{
		"characters": len(req.State.Query), "questions": len(req.Questions),
	})
	res, err := d.inner.Ask(ctx, req)
	if res == nil {
		d.trace.finish(call, nil, nil, err)
		return res, err
	}
	call.Answered(res.Model)
	call.SetAttributes(attribute.String("langfuse.observation.model.name", cmp.Or(res.Model, req.Model)))
	if res.Usage.Available {
		call.SetAttributes(
			attribute.Int("gen_ai.usage.input_tokens", res.Usage.InputTokens),
			attribute.Int("gen_ai.usage.output_tokens", res.Usage.OutputTokens),
		)
	}
	d.trace.finish(call, res.Usage.Cost, map[string]any{"answers": len(res.Answers)}, err)
	return res, err
}
