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

// textLimit bounds what one call puts on its span.
const textLimit = 50_000

// callTracer traces the calls that aren't chats: their sizes, or their text
// when that is recorded.
type callTracer struct {
	tel      otelSDK.TelemetryProvider
	provider string
	local    bool
}

func (r *resolver) tracer(m sharedModel.UserLLMModel) callTracer {
	return callTracer{tel: r.tel, provider: string(m.Provider), local: m.Local()}
}

func (t callTracer) start(
	ctx context.Context, kind string, purpose sharedModel.LLMUsagePurpose, model string, sizes, text any,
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
	t.record(call, true, sizes, text)
	return ctx, call
}

// record puts text on the call when that is allowed, else only its sizes.
func (t callTracer) record(call *telemetry.Call, input bool, sizes, text any) {
	all := otelSDK.RecordsText(t.tel)
	if all {
		sizes = text
	}
	body, err := telemetry.JSON(sizes, textLimit)
	if err != nil {
		return
	}
	key := "langfuse.observation.output"
	if input {
		key = "langfuse.observation.input"
	}
	call.SetAttributes(attribute.String(key, body))
	if all {
		call.Said(input, body)
	}
}

func (t callTracer) finish(call *telemetry.Call, cost *float64, sizes, text any, err error) {
	defer call.Done()
	if cost == nil && t.local {
		cost = new(0.0)
	}
	call.Cost(cost)
	if err != nil {
		call.Failed(telemetry.Reason(err, otelSDK.RecordsText(t.tel)))
		return
	}
	t.record(call, false, sizes, text)
}

type tracedEmbedder struct {
	inner client.Embedder
	trace callTracer
}

func (e tracedEmbedder) Embed(ctx context.Context, model, text string) ([]float64, error) {
	ctx, call := e.trace.start(ctx, "embedding", sharedModel.LLMPurposeEmbedding, model, map[string]any{"characters": len(text)}, text)
	vector, err := e.inner.Embed(ctx, model, text)
	size := map[string]any{"dimensions": len(vector)} // the numbers say nothing to a reader
	e.trace.finish(call, nil, size, size, err)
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
	}, req)
	res, err := d.inner.Ask(ctx, req)
	if res == nil {
		d.trace.finish(call, nil, nil, nil, err)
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
	d.trace.finish(call, res.Usage.Cost, map[string]any{"answers": len(res.Answers)}, res.Answers, err)
	return res, err
}
