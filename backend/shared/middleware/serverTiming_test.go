package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// fakeQueries stands in for the Postgres tracer: two queries, 3 ms in all.
func fakeQueries(ctx context.Context) {
	timing := utils.RequestTimingFromContext(ctx)
	timing.AddQuery(2 * time.Millisecond)
	timing.AddQuery(time.Millisecond)
}

func timingRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(ServerTiming(), ETagMiddleware())
	r.GET("/json", func(c *gin.Context) {
		fakeQueries(c.Request.Context())
		c.JSON(http.StatusOK, gin.H{"a": 1})
	})
	r.DELETE("/empty", func(c *gin.Context) {
		fakeQueries(c.Request.Context())
		c.Status(http.StatusNoContent)
	})
	return r
}

func TestServerTiming_ReportsDatabaseTime(t *testing.T) {
	r := timingRouter()

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/json", nil))
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Regexp(t, `^db;dur=3\.0;desc="2 queries", pool;dur=0\.0, total;dur=\d+\.\d$`, w.Header().Get("Server-Timing"))
	assert.JSONEq(t, `{"a":1}`, w.Body.String())

	// A 304 from the ETag check still says what the server spent.
	req := httptest.NewRequest(http.MethodGet, "/json", nil)
	req.Header.Set("If-None-Match", w.Header().Get("ETag"))
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusNotModified, w.Code)
	assert.Contains(t, w.Header().Get("Server-Timing"), `db;dur=3.0;desc="2 queries"`)
}

func TestServerTiming_ResponseWithoutBody(t *testing.T) {
	w := httptest.NewRecorder()
	timingRouter().ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/empty", nil))
	assert.Equal(t, http.StatusNoContent, w.Code)
	assert.Contains(t, w.Header().Get("Server-Timing"), `db;dur=3.0;desc="2 queries"`)
}

func TestServerTiming_PutsDatabaseTimeOnTheRequestSpan(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tracer := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)).Tracer("test")

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) { // stands in for otelgin
		ctx, span := tracer.Start(c.Request.Context(), "GET /json")
		c.Request = c.Request.WithContext(ctx)
		c.Next()
		span.End()
	})
	r.Use(ServerTiming())
	r.GET("/json", func(c *gin.Context) {
		fakeQueries(c.Request.Context())
		c.JSON(http.StatusOK, gin.H{})
	})
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/json", nil))

	spans := recorder.Ended()
	require.Len(t, spans, 1)
	attrs := map[string]any{}
	for _, a := range spans[0].Attributes() {
		attrs[string(a.Key)] = a.Value.AsInterface()
	}
	assert.Equal(t, 3.0, attrs["pennywise.db.duration_ms"])
	assert.Equal(t, int64(2), attrs["pennywise.db.queries"])
}
