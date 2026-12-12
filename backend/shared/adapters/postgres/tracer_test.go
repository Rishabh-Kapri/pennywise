package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func useRecorder(t *testing.T) *tracetest.SpanRecorder {
	recorder := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	t.Cleanup(func() { otel.SetTracerProvider(previous) })
	return recorder
}

func TestDBTracer_SpanInsideATracedRequest(t *testing.T) {
	recorder := useRecorder(t)
	ctx, timing := utils.WithRequestTiming(context.Background())
	ctx, parent := otel.Tracer("test").Start(ctx, "GET /api/accounts")

	sql := "SELECT id FROM accounts WHERE budget_id = $1"
	qctx := dbTracer{}.TraceQueryStart(ctx, nil, pgx.TraceQueryStartData{SQL: sql, Args: []any{"secret"}})
	dbTracer{}.TraceQueryEnd(qctx, nil, pgx.TraceQueryEndData{Err: pgx.ErrNoRows})
	parent.End()

	spans := recorder.Ended()
	require.Len(t, spans, 2)
	q := spans[0]
	assert.Equal(t, "SELECT", q.Name())
	assert.Equal(t, parent.SpanContext().SpanID(), q.Parent().SpanID())
	assert.Equal(t, codes.Unset, q.Status().Code, "no rows is not a failure")
	for _, a := range q.Attributes() {
		assert.NotContains(t, a.Value.Emit(), "secret", "parameters must never be recorded")
	}
	_, queries := timing.DB()
	assert.Equal(t, int64(1), queries)
}

func TestDBTracer_MarksFailedQueries(t *testing.T) {
	recorder := useRecorder(t)
	ctx, parent := otel.Tracer("test").Start(context.Background(), "req")
	qctx := dbTracer{}.TraceQueryStart(ctx, nil, pgx.TraceQueryStartData{SQL: "UPDATE x SET y = 1"})
	dbTracer{}.TraceQueryEnd(qctx, nil, pgx.TraceQueryEndData{Err: errors.New("deadlock")})
	parent.End()

	require.Len(t, recorder.Ended(), 2)
	assert.Equal(t, codes.Error, recorder.Ended()[0].Status().Code)
}

func TestDBTracer_NoSpanOutsideARequest(t *testing.T) {
	recorder := useRecorder(t)
	qctx := dbTracer{}.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{SQL: "SELECT 1"})
	dbTracer{}.TraceQueryEnd(qctx, nil, pgx.TraceQueryEndData{})
	assert.Empty(t, recorder.Ended(), "job pollers must not create root spans")
}

func TestOperationName(t *testing.T) {
	assert.Equal(t, "WITH", operationName("\n  with t AS (SELECT 1) SELECT * FROM t"))
	assert.Equal(t, "INSERT", operationName("insert into a(b) values ($1)"))
	assert.Equal(t, "QUERY", operationName("  "))
}
