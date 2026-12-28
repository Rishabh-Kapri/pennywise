package utils

import (
	"context"
	"sync/atomic"
	"time"
)

const requestTimingKey contextKey = "requestTiming"

// RequestTiming adds up where one request spent its time (times in nanoseconds):
// database queries and waiting for a free connection. The Postgres adapter
// writes to it; the ServerTiming middleware reads it. Safe to use from several
// goroutines.
type RequestTiming struct{ Queries, QueryTime, PoolWait atomic.Int64 }

// WithRequestTiming starts a tally for one request.
func WithRequestTiming(ctx context.Context) (context.Context, *RequestTiming) {
	t := &RequestTiming{}
	return context.WithValue(ctx, requestTimingKey, t), t
}

// RequestTimingFromContext returns the request's tally. Outside a request it
// is one nobody reads.
func RequestTimingFromContext(ctx context.Context) *RequestTiming {
	if t, ok := ctx.Value(requestTimingKey).(*RequestTiming); ok {
		return t
	}
	return &RequestTiming{}
}

// AddQuery records one database query (or batch) and how long it took.
func (t *RequestTiming) AddQuery(d time.Duration) {
	t.QueryTime.Add(int64(d))
	t.Queries.Add(1)
}
