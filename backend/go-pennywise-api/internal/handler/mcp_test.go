package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/agenttools"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
)

type mcpWorld struct {
	repository.AgentConnectionRepository
	repository.AgentDataRepository
	connections map[string]model.AgentConnection
	member      bool
	allowed     bool
	asked       []uuid.UUID
}

func (w *mcpWorld) Use(_ context.Context, hash string) (*model.AgentConnection, error) {
	if c, ok := w.connections[hash]; ok {
		return &c, nil
	}
	return nil, repository.ErrNotFound
}

type mcpMembers struct {
	repository.BudgetMemberRepository
	*mcpWorld
}

func (w mcpMembers) Role(context.Context, uuid.UUID, uuid.UUID) (model.BudgetRole, error) {
	if !w.member {
		return "", repository.ErrNotFound
	}
	return model.BudgetRoleViewer, nil
}

func (w *mcpWorld) Check(context.Context, string, int64) (*service.RateLimitResult, error) {
	return &service.RateLimitResult{Allowed: w.allowed, RetryAfter: time.Second}, nil
}

func (w *mcpWorld) Names(_ context.Context, budget uuid.UUID) ([]model.Named, error) {
	w.asked = append(w.asked, budget)
	return []model.Named{{Kind: model.NamedPayee, ID: uuid.New(), Name: "Suresh Kumar"}, {Kind: model.NamedPayee, ID: uuid.New(), Name: "Swiggy"}}, nil
}

func (w *mcpWorld) SyncStatus(context.Context, uuid.UUID, uuid.UUID) (model.SyncStatus, error) {
	return model.SyncStatus{}, nil
}

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	r.Header.Set("X-Budget-ID", uuid.NewString()) // must count for nothing
	return http.DefaultTransport.RoundTrip(r)
}

func TestMCP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx := context.Background()
	w := &mcpWorld{connections: map[string]model.AgentConnection{}, member: true, allowed: true}
	add := func(privacy model.AgentPrivacy) (string, uuid.UUID) {
		key, err := model.NewAgentKey()
		require.NoError(t, err)
		c := model.AgentConnection{ID: uuid.New(), BudgetID: uuid.New(), UserID: uuid.New(), KeyHash: utils.Hash(key), Access: model.AgentAccessRead, Privacy: privacy}
		w.connections[c.KeyHash] = c
		return key, c.BudgetID
	}
	redacted, budget := add(model.AgentPrivacyRedacted)
	exact, otherBudget := add(model.AgentPrivacyExact)

	router := gin.New()
	router.Any("/api/mcp", MCP{
		Connections: service.AgentConnections{Repo: w, Members: mcpMembers{mcpWorld: w}}, Limit: w,
		Tools: agenttools.New(agenttools.Deps{Data: w, Sync: w}),
	}.Handler())
	server := httptest.NewServer(router)
	defer server.Close()
	connect := func(key string) (*mcp.ClientSession, error) {
		return mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx,
			&mcp.StreamableClientTransport{Endpoint: server.URL + "/api/mcp", HTTPClient: &http.Client{Transport: bearer(key)}, MaxRetries: -1}, nil)
	}
	find := func(session *mcp.ClientSession, query string) string {
		t.Helper()
		out, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "find", Arguments: map[string]any{"query": query}})
		require.NoError(t, err)
		return out.Content[0].(*mcp.TextContent).Text
	}

	session, err := connect(redacted)
	require.NoError(t, err)
	defer session.Close()
	require.Contains(t, session.InitializeResult().Instructions, "get_overview")
	tools, err := session.ListTools(ctx, nil)
	require.NoError(t, err)
	require.Len(t, tools.Tools, 5)
	for _, tool := range tools.Tools {
		require.True(t, tool.Annotations.ReadOnlyHint, tool.Name)
	}
	require.NotContains(t, find(session, "suresh"), "Suresh")
	require.Contains(t, find(session, "swiggy"), "Swiggy")

	second, err := connect(exact)
	require.NoError(t, err)
	defer second.Close()
	require.Contains(t, find(second, "suresh"), "Suresh Kumar")
	require.Equal(t, []uuid.UUID{budget, budget, otherBudget}, w.asked, "each key opens its own budget, whatever the header says")

	bad, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "find", Arguments: map[string]any{"nope": 1}})
	require.NoError(t, err)
	require.True(t, bad.IsError, "a mistake comes back as something the agent can read")

	status := func(key string) int {
		req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/mcp", nil)
		res, err := bearer(key).RoundTrip(req)
		require.NoError(t, err)
		res.Body.Close()
		return res.StatusCode
	}
	fresh, err := model.NewAgentKey()
	require.NoError(t, err)
	for _, key := range []string{"", "nonsense", fresh, "pwk_v1_" + fresh[7:]} {
		require.Equal(t, http.StatusUnauthorized, status(key))
	}
	w.allowed = false
	require.Equal(t, http.StatusTooManyRequests, status(redacted))
	w.allowed, w.member = true, false
	require.Equal(t, http.StatusUnauthorized, status(redacted), "gone once they leave the budget")
}
