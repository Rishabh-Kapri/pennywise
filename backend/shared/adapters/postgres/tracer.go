package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const tracerScope = "pennywise/db"

// slowPoolWait is the wait for a free connection worth its own span.
const slowPoolWait = time.Millisecond

// dbTracer times every query. It adds the time to the request's tally
// (utils.RequestTiming, shown in the Server-Timing header) and, inside a
// traced request, records a span with the SQL text. Parameters are never
// recorded: the text holds only $1-style placeholders. Queries outside a
// traced request (job pollers, startup) get no span, so they don't flood
// the trace backend with root spans.
type dbTracer struct{}

var (
	_ pgx.QueryTracer       = dbTracer{}
	_ pgx.BatchTracer       = dbTracer{}
	_ pgxpool.AcquireTracer = dbTracer{}
)

type queryStartKey struct{}
type acquireStartKey struct{}

func (dbTracer) tracer() trace.Tracer { return otel.Tracer(tracerScope) }

func (t dbTracer) start(ctx context.Context, name, sql string) context.Context {
	if trace.SpanContextFromContext(ctx).IsValid() {
		ctx, _ = t.tracer().Start(ctx, name,
			trace.WithSpanKind(trace.SpanKindClient),
			trace.WithAttributes(
				attribute.String("db.system.name", "postgresql"),
				attribute.String("db.query.text", sql),
			),
		)
	}
	return context.WithValue(ctx, queryStartKey{}, time.Now())
}

func (dbTracer) end(ctx context.Context, err error) {
	if start, ok := ctx.Value(queryStartKey{}).(time.Time); ok {
		utils.RequestTimingFromContext(ctx).AddQuery(time.Since(start))
	}
	span := trace.SpanFromContext(ctx)
	if !span.IsRecording() {
		return
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	span.End()
}

func (t dbTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	return t.start(ctx, operationName(data.SQL), data.SQL)
}

func (t dbTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	t.end(ctx, data.Err)
}

func (t dbTracer) TraceBatchStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceBatchStartData) context.Context {
	sql := ""
	if data.Batch != nil && len(data.Batch.QueuedQueries) > 0 {
		sql = data.Batch.QueuedQueries[0].SQL
	}
	return t.start(ctx, "BATCH", sql)
}

func (dbTracer) TraceBatchQuery(context.Context, *pgx.Conn, pgx.TraceBatchQueryData) {}

func (t dbTracer) TraceBatchEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceBatchEndData) {
	t.end(ctx, data.Err)
}

func (dbTracer) TraceAcquireStart(ctx context.Context, _ *pgxpool.Pool, _ pgxpool.TraceAcquireStartData) context.Context {
	return context.WithValue(ctx, acquireStartKey{}, time.Now())
}

// TraceAcquireEnd records the wait. Only a wait long enough to mean the pool
// was busy gets a span; a free connection takes microseconds.
func (t dbTracer) TraceAcquireEnd(ctx context.Context, _ *pgxpool.Pool, data pgxpool.TraceAcquireEndData) {
	start, ok := ctx.Value(acquireStartKey{}).(time.Time)
	if !ok {
		return
	}
	wait := time.Since(start)
	utils.RequestTimingFromContext(ctx).PoolWait.Add(int64(wait))
	if wait < slowPoolWait || !trace.SpanContextFromContext(ctx).IsValid() {
		return
	}
	_, span := t.tracer().Start(ctx, "pool.acquire",
		trace.WithTimestamp(start),
		trace.WithAttributes(attribute.String("db.system.name", "postgresql")),
	)
	if data.Err != nil {
		span.RecordError(data.Err)
		span.SetStatus(codes.Error, data.Err.Error())
	}
	span.End()
}

// operationName is the statement's first keyword (SELECT, INSERT, WITH...),
// a low-cardinality span name; the full text is in db.query.text.
func operationName(sql string) string {
	sql = strings.TrimSpace(sql)
	if i := strings.IndexAny(sql, " \t\n("); i > 0 {
		sql = sql[:i]
	}
	if sql == "" {
		return "QUERY"
	}
	return strings.ToUpper(sql)
}
