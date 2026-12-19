package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/gin-gonic/gin"
)

const (
	maxLoggedBodyBytes = 4 * 1024
)

// bodyLoggingEnv turns on body logging. It's off unless set, and even then
// only at debug level: bodies carry passwords, AI keys and tokens, so they're
// redacted, capped, and logged only as JSON.
const bodyLoggingEnv = "LOG_HTTP_BODIES"

type responseBodyWriter struct {
	gin.ResponseWriter
	body *bytes.Buffer
}

// Write keeps at most maxLoggedBodyBytes+1 bytes for the log (the +1 marks
// it truncated) and passes everything on.
func (w *responseBodyWriter) Write(data []byte) (int, error) {
	w.keep(data)
	return w.ResponseWriter.Write(data)
}

func (w *responseBodyWriter) WriteString(s string) (int, error) {
	w.keep([]byte(s))
	return w.ResponseWriter.WriteString(s)
}

func (w *responseBodyWriter) keep(data []byte) {
	if room := maxLoggedBodyBytes + 1 - w.body.Len(); room > 0 {
		if len(data) > room {
			data = data[:room]
		}
		_, _ = w.body.Write(data)
	}
}

// RequestLogger is a Gin middleware that logs request and response details.
// It also generates/extracts a Correlation ID.
func RequestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		ctx := c.Request.Context()

		// Prefer correlation ID already normalized into context.
		correlationID := utils.CorrelationIDFromContext(ctx)
		if correlationID == "" {
			correlationID = c.GetHeader(utils.HeaderCorrelationID)
			if correlationID == "" {
				correlationID = utils.NewCorrelationID()
			}
			ctx = utils.WithCorrelationID(ctx, correlationID)
			c.Request = c.Request.WithContext(ctx)
		}

		logger := logger.Logger(ctx)
		debugLogging := os.Getenv(bodyLoggingEnv) == "true" &&
			logger.Enabled(c.Request.Context(), slog.LevelDebug)

		var requestBody string
		var responseWriter *responseBodyWriter
		// If debug logging is enabled, capture request body and response body
		if debugLogging {
			requestBody = captureRequestBody(c)
			responseWriter = &responseBodyWriter{
				ResponseWriter: c.Writer,
				body:           bytes.NewBuffer(nil),
			}
			c.Writer = responseWriter
		}

		// Process request
		c.Next()

		// Log after request completes
		duration := time.Since(start)
		status := c.Writer.Status()

		attrs := []slog.Attr{
			slog.String("correlation_id", correlationID),
			slog.String("method", c.Request.Method),
			slog.String("path", c.Request.URL.Path),
			slog.Int("status", status),
			slog.Int64("duration_ms", duration.Milliseconds()),
			slog.String("client_ip", c.ClientIP()),
		}

		if len(c.Errors) > 0 {
			attrs = append(attrs, slog.String("error", c.Errors.String()))
		}

		if debugLogging {
			if requestBody != "" {
				attrs = append(attrs, slog.String("request_body", requestBody))
			}
			if responseWriter != nil && responseWriter.body.Len() > 0 {
				attrs = append(attrs, slog.String("response_body", loggableBody(responseWriter.body.Bytes())))
			}
		}

		level := slog.LevelInfo
		if status >= 500 {
			level = slog.LevelError
		} else if status >= 400 {
			level = slog.LevelWarn
		}

		logger.LogAttrs(c.Request.Context(), level, "request completed", attrs...)
	}
}

// captureRequestBody reads at most maxLoggedBodyBytes+1 bytes for the log
// and puts them back in front of the rest, so the handler (and its own size
// limit) still sees the whole body.
func captureRequestBody(c *gin.Context) string {
	if c.Request == nil || c.Request.Body == nil {
		return ""
	}
	head, err := io.ReadAll(io.LimitReader(c.Request.Body, maxLoggedBodyBytes+1))
	c.Request.Body = readCloser{io.MultiReader(bytes.NewReader(head), c.Request.Body), c.Request.Body}
	if err != nil {
		return "<error reading body>"
	}
	return loggableBody(head)
}

type readCloser struct {
	io.Reader
	io.Closer
}

// loggableBody is the body with secrets redacted, or a placeholder when it
// isn't complete JSON (a cut-off or non-JSON body can't be redacted).
func loggableBody(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	if len(body) > maxLoggedBodyBytes {
		return "<not logged: over 4KB>"
	}
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		return "<not logged: not JSON>"
	}
	out, err := json.Marshal(redact(v))
	if err != nil {
		return "<not logged>"
	}
	return string(out)
}

// secretKeyParts mark a JSON key whose value is never logged.
var secretKeyParts = []string{"password", "secret", "token", "apikey", "api_key", "key", "credential", "authorization", "code", "cookie"}

func redact(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			lower := strings.ToLower(k)
			secret := false
			for _, part := range secretKeyParts {
				if strings.Contains(lower, part) {
					secret = true
					break
				}
			}
			if secret {
				t[k] = "[redacted]"
			} else {
				t[k] = redact(val)
			}
		}
		return t
	case []any:
		for i := range t {
			t[i] = redact(t[i])
		}
		return t
	default:
		return v
	}
}
