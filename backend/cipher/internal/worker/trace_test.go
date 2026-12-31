package worker

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
)

type traceTelemetry struct{ provider *sdktrace.TracerProvider }

func (t traceTelemetry) TraceStartWithScope(ctx context.Context, scope, name string) (context.Context, trace.Span) {
	return t.provider.Tracer(scope).Start(ctx, name)
}
func (traceTelemetry) Shutdown(context.Context) error { return nil }

type receiptModel struct {
	llm.LLM
	err error
}

func (m receiptModel) Chat(context.Context, model.ChatRequest, *string) (*model.ChatResponse, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &model.ChatResponse{Model: "gemma", Usage: model.Usage{Cost: new(0.0042)}, Message: model.AgentMessage{
		Content: []model.ContentBlock{{Type: "text", Text: `{"shop":"secret"}`}},
	}}, nil
}

// A trace says which job and step a call was for and how big it was, never
// what it said.
func TestJobTrace(t *testing.T) {
	for name, tt := range map[string]struct {
		err    error
		status string
	}{
		"read":   {nil, ""},
		"failed": {errs.New(errs.CodeAIModelUnreachable, "couldn't send secret"), string(errs.CodeAIModelUnreachable)},
	} {
		t.Run(name, func(t *testing.T) {
			sink := tracetest.NewInMemoryExporter()
			tel := traceTelemetry{sdktrace.NewTracerProvider(sdktrace.WithSyncer(sink))}
			client := llm.NewObservedLLM(receiptModel{err: tt.err}, tel, llm.LocalProvider).
				WithPrivacy(func(ctx context.Context) *privacy.Session {
					return privacy.NewSession(nil, llmusage.PurposeFrom(ctx, model.LLMPurposeOther))
				})
			root := uuid.New()
			j := &job.Job{ID: uuid.New(), RootJobID: &root, Type: model.JobTypeReceiptRead, Attempt: 2}
			_, _ = withTrace(tel, func(ctx context.Context, _ *job.Job) (json.RawMessage, error) {
				_, err := client.Chat(llmusage.WithPurpose(ctx, model.LLMPurposeReceiptRead), model.ChatRequest{
					Provider: "ollama", Model: "gemma",
					Messages: []model.AgentMessage{{Role: model.RoleUser, Content: []model.ContentBlock{{Type: "text", Text: "secret"}}, Images: []string{"secret"}}},
				}, nil)
				return nil, err
			})(context.Background(), j)

			spans := sink.GetSpans()
			require.Len(t, spans, 2)
			call, parent := spans[0], spans[1]
			require.Equal(t, "receipt_read gemma", call.Name)
			require.Equal(t, model.JobTypeReceiptRead, parent.Name)
			require.Equal(t, parent.SpanContext.SpanID(), call.Parent.SpanID())
			// A call describes its job by itself: the job's span comes last.
			own := map[string]string{}
			for _, a := range call.Attributes {
				own[string(a.Key)] = a.Value.Emit()
			}
			require.Equal(t, root.String(), own["langfuse.session.id"])
			require.Equal(t, j.ID.String(), own["langfuse.trace.metadata.job_id"])
			require.Contains(t, own["langfuse.trace.input"], model.JobTypeReceiptRead)
			require.Contains(t, own["langfuse.observation.input"], `"images":1`)
			if tt.err == nil {
				require.JSONEq(t, `{"total":0.0042}`, own["langfuse.observation.cost_details"])
			}
			attrs := map[string]string{}
			for _, span := range spans {
				for _, a := range span.Attributes {
					attrs[string(a.Key)] = a.Value.Emit()
				}
				require.Contains(t, span.Status.Description, tt.status)
			}
			require.Equal(t, model.JobTypeReceiptRead, attrs["langfuse.trace.name"])
			require.Equal(t, root.String(), attrs["langfuse.session.id"])
			require.Equal(t, "2", attrs["langfuse.trace.metadata.attempt"])
			require.Equal(t, "1", attrs["langfuse.trace.metadata.model_calls"])
			require.Equal(t, "receipt_read", attrs["langfuse.observation.metadata.purpose"])
			require.Equal(t, "local", attrs["langfuse.observation.metadata.runs_on"])
			require.Contains(t, attrs["langfuse.trace.output"], `"step":"receipt_read"`)
			require.Contains(t, attrs["langfuse.trace.output"], tt.status)
			raw, err := json.Marshal(spans)
			require.NoError(t, err)
			require.NotContains(t, string(raw), "secret")
		})
	}
}

type recordingTelemetry struct{ traceTelemetry }

func (recordingTelemetry) RecordsText() bool { return true }

// With LANGFUSE_RECORD_TEXT everything is in the job's own output too, because
// Langfuse's download leaves out what each call was sent and answered.
func TestJobTraceWithText(t *testing.T) {
	for _, failure := range []error{nil, errs.New(errs.CodeAIModelUnreachable, "secret reason")} {
		sink := tracetest.NewInMemoryExporter()
		tel := recordingTelemetry{traceTelemetry{sdktrace.NewTracerProvider(sdktrace.WithSyncer(sink))}}
		client := llm.NewObservedLLM(receiptModel{err: failure}, tel, llm.LocalProvider).
			WithPrivacy(func(context.Context) *privacy.Session { return privacy.NewSession(nil, model.LLMPurposeReceiptRead) })
		for _, kind := range []string{model.JobTypeReceiptRead, model.JobTypeStatementExtract} {
			sink.Reset()
			j := &job.Job{ID: uuid.New(), Type: kind, Payload: []byte(`{"password":"sealed"}`)}
			_, _ = withTrace(tel, func(ctx context.Context, _ *job.Job) (json.RawMessage, error) {
				_, err := client.Chat(ctx, model.ChatRequest{Model: "gemma", Messages: []model.AgentMessage{
					{Role: model.RoleUser, Content: []model.ContentBlock{{Type: "text", Text: "read this"}}, Images: []string{"pixels"}},
				}}, nil)
				return json.RawMessage(`{"items":7}`), err
			})(context.Background(), j)
			attrs := map[string]string{}
			for _, a := range sink.GetSpans()[1].Attributes {
				attrs[string(a.Key)] = a.Value.Emit()
			}
			output := attrs["langfuse.trace.output"]
			require.Contains(t, output, "read this")
			require.Contains(t, output, `"items":7`)
			if failure == nil {
				require.Contains(t, output, `\"shop\":\"secret\"`)
			} else {
				require.Contains(t, output, "secret reason")
			}
			require.NotContains(t, output, "pixels")
			require.Equal(t, kind == model.JobTypeReceiptRead, strings.Contains(attrs["langfuse.trace.input"], "sealed"), kind)
		}
	}
}
