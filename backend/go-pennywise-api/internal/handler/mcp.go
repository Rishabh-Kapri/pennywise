package handler

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/agenttools"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/gin-gonic/gin"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	agentCallsPerMinute = 120
	maxMCPBody          = 256 << 10
)

// MCP serves /api/mcp, where connected agents use the tools. Each request
// stands alone: its key says which budget it is for.
type MCP struct {
	Connections service.AgentConnections
	Limit       service.RateLimitService
	Tools       *agenttools.Tools
}

type agentConnectionKey struct{}

// Handler is the whole endpoint, sign-in included.
func (h MCP) Handler() gin.HandlerFunc {
	server := mcp.NewServer(&mcp.Implementation{Name: "pennywise", Title: "Pennywise", Version: "1"},
		&mcp.ServerOptions{Instructions: agenttools.Instructions})
	closed := false
	for _, tool := range h.Tools.List() {
		server.AddTool(&mcp.Tool{
			Name: tool.Name, Title: tool.Title, Description: tool.Description, InputSchema: tool.Input,
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closed},
		}, h.call)
	}
	serve := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, MaxRequestBodyBytes: maxMCPBody,
		// That check refuses a proxy on the same machine. It guards servers with
		// no sign-in, and this one needs a key.
		DisableLocalhostProtection: true,
	})
	return func(c *gin.Context) {
		key, _ := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		ctx, connection, err := h.Connections.Authenticate(c.Request.Context(), strings.TrimSpace(key))
		if errors.Is(err, service.ErrAgentKey) {
			c.Header("WWW-Authenticate", "Bearer")
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
			return
		}
		if err != nil {
			h.broken(c, "agent sign-in", err)
			return
		}
		limit, err := h.Limit.Check(ctx, connection.KeyHash, agentCallsPerMinute)
		if err != nil {
			h.broken(c, "agent rate limit", err)
			return
		}
		if !limit.Allowed {
			c.Header("Retry-After", strconv.Itoa(int(math.Ceil(limit.RetryAfter.Seconds()))))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many calls; wait a moment"})
			return
		}
		c.Header("Cache-Control", "no-store")
		serve.ServeHTTP(c.Writer, c.Request.WithContext(context.WithValue(ctx, agentConnectionKey{}, connection)))
	}
}

func (h MCP) broken(c *gin.Context, what string, err error) {
	logger.Logger(c.Request.Context()).Error(what, "error", err)
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Pennywise couldn't answer; try again"})
}

func (h MCP) call(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	connection, ok := ctx.Value(agentConnectionKey{}).(*model.AgentConnection)
	if !ok {
		return nil, errors.New("not signed in")
	}
	start := time.Now()
	answer, err := h.Tools.Call(ctx, agenttools.Viewer{Privacy: connection.Privacy, AliasKey: connection.ID[:]}, req.Params.Name, req.Params.Arguments)
	// What was asked and answered stays out of the log.
	log := logger.Logger(ctx).With("connection", connection.ID, "tool", req.Params.Name, "duration_ms", time.Since(start).Milliseconds())
	var mistake *agenttools.InputError
	switch {
	case errors.As(err, &mistake):
		log.Info("agent tool refused its input")
		return toolText(mistake.Message, true), nil
	case err != nil:
		log.Error("agent tool failed", "error", err)
		return toolText("Pennywise couldn't answer this. Try again later.", true), nil
	}
	var text strings.Builder
	encoder := json.NewEncoder(&text)
	encoder.SetEscapeHTML(false) // "Cab & Metro", not \u0026
	if err := encoder.Encode(answer); err != nil {
		return nil, err
	}
	log.Info("agent tool call")
	return toolText(strings.TrimSpace(text.String()), false), nil
}

func toolText(text string, failed bool) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}, IsError: failed}
}
