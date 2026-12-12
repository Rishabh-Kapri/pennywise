package utils

import (
	"context"
	"sync/atomic"
	"time"
)

const requestTimingKey contextKey = "requestTiming"

// RequestTiming adds up where one request spent its time: database queries
// and waiting for a free connection. The Postgres adapter writes to it; the
// ServerTiming middleware reads it. Safe to use from several goroutines.
type RequestTiming struct {
	dbNanos   atomic.Int64
	dbQueries atomic.Int64
	waitNanos atomic.Int64
}

// WithRequestTiming starts a tally for one request.
func WithRequestTiming(ctx context.Context) (context.Context, *RequestTiming) {
	t := &RequestTiming{}
	return context.WithValue(ctx, requestTimingKey, t), t
}

// RequestTimingFromContext returns the request's tally, or nil outside a request.
func RequestTimingFromContext(ctx context.Context) *RequestTiming {
	t, _ := ctx.Value(requestTimingKey).(*RequestTiming)
	return t
}

// AddQuery records one database query (or batch) and how long it took.
func (t *RequestTiming) AddQuery(d time.Duration) {
	if t == nil {
		return
	}
	t.dbNanos.Add(int64(d))
	t.dbQueries.Add(1)
}

// AddPoolWait records time spent waiting for a connection from the pool.
func (t *RequestTiming) AddPoolWait(d time.Duration) {
	if t == nil {
		return
	}
	t.waitNanos.Add(int64(d))
}

// DB returns the total query time and the number of queries.
func (t *RequestTiming) DB() (time.Duration, int64) {
	return time.Duration(t.dbNanos.Load()), t.dbQueries.Load()
}

// PoolWait returns the total time spent waiting for a connection.
func (t *RequestTiming) PoolWait() time.Duration {
	return time.Duration(t.waitNanos.Load())
}
