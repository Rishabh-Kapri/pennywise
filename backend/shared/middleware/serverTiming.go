package middleware

import (
	"fmt"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

const serverTimingHeader = "Server-Timing"

// ServerTiming tallies the database time of each request (through the
// Postgres adapter's tracer) and reports it two ways: a Server-Timing header,
// which browser dev tools show under Timing, and attributes on the request's
// trace span. Put it right after otelgin, so the span exists and the
// "total" covers every other middleware (auth, membership, ETag, gzip).
//
//	Server-Timing: db;dur=4.1;desc="3 queries", pool;dur=0.0, total;dur=6.8
func ServerTiming() gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, timing := utils.WithRequestTiming(c.Request.Context())
		c.Request = c.Request.WithContext(ctx)
		w := &timingWriter{ResponseWriter: c.Writer, start: time.Now(), timing: timing}
		c.Writer = w
		c.Next()
		// A response with no body is flushed by gin itself, not through w.
		w.stamp()

		db, queries := timing.DB()
		trace.SpanFromContext(ctx).SetAttributes(
			attribute.Float64("pennywise.db.duration_ms", millis(db)),
			attribute.Int64("pennywise.db.queries", queries),
			attribute.Float64("pennywise.db.pool_wait_ms", millis(timing.PoolWait())),
		)
	}
}

type timingWriter struct {
	gin.ResponseWriter
	start   time.Time
	timing  *utils.RequestTiming
	stamped bool
}

// stamp sets the header once, just before the status line goes out: after
// that, headers can't change. Buffered responses (ETag) go out after the
// handler returns, so their numbers are complete.
func (w *timingWriter) stamp() {
	if w.stamped || w.Written() {
		return
	}
	w.stamped = true
	db, queries := w.timing.DB()
	w.Header().Set(serverTimingHeader, fmt.Sprintf(
		`db;dur=%.1f;desc="%d queries", pool;dur=%.1f, total;dur=%.1f`,
		millis(db), queries, millis(w.timing.PoolWait()), millis(time.Since(w.start)),
	))
}

func millis(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func (w *timingWriter) WriteHeader(code int) {
	w.stamp()
	w.ResponseWriter.WriteHeader(code)
}

func (w *timingWriter) WriteHeaderNow() {
	w.stamp()
	w.ResponseWriter.WriteHeaderNow()
}

func (w *timingWriter) Write(b []byte) (int, error) {
	w.stamp()
	return w.ResponseWriter.Write(b)
}

func (w *timingWriter) WriteString(s string) (int, error) {
	w.stamp()
	return w.ResponseWriter.WriteString(s)
}
