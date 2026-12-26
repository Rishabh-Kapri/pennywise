package handler

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type agentLimit struct{ allowed bool }

func (l *agentLimit) Check(context.Context, string, int64) (*service.RateLimitResult, error) {
	return &service.RateLimitResult{Allowed: l.allowed, RetryAfter: time.Second}, nil
}

func TestAgentProxy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var got *http.Request
	cipher := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		body, _ := io.ReadAll(r.Body)
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write(append([]byte("cipher got "), body...))
	}))
	defer cipher.Close()
	limit := &agentLimit{allowed: true}
	handle, err := AgentProxy{Cipher: cipher.URL, Limit: limit}.Handler()
	require.NoError(t, err)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(utils.WithInternalAuthToken(c.Request.Context(), "ours"))
	})
	router.Any("/api/mcp", handle)
	api := httptest.NewServer(router)
	defer api.Close()

	key, err := model.NewAgentKey()
	require.NoError(t, err)
	ask := func(key string) (int, string) {
		req, _ := http.NewRequest(http.MethodPost, api.URL+"/api/mcp", strings.NewReader("hello"))
		for name, value := range map[string]string{
			"Authorization": "Bearer " + key, "Mcp-Protocol-Version": "v", "Cookie": "session=1", "Origin": "https://example.com",
			utils.HeaderInternalToken: "made up", utils.HeaderUserID: "made up", utils.HeaderBudgetID: "made up",
		} {
			req.Header.Set(name, value)
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(body)
	}

	status, body := ask(key)
	require.Equal(t, http.StatusAccepted, status)
	require.Equal(t, "cipher got hello", body)
	require.Equal(t, "/api/mcp", got.URL.Path)
	require.Equal(t, "Bearer "+key, got.Header.Get("Authorization"))
	require.Equal(t, "v", got.Header.Get("Mcp-Protocol-Version"))
	require.Equal(t, "ours", got.Header.Get(utils.HeaderInternalToken))
	for _, name := range []string{"Cookie", "Origin", utils.HeaderUserID, utils.HeaderBudgetID} {
		require.Empty(t, got.Header.Get(name), name)
	}

	got = nil
	status, _ = ask("pwk_v1_" + key[7:])
	require.Equal(t, http.StatusUnauthorized, status)
	limit.allowed = false
	status, _ = ask(key)
	require.Equal(t, http.StatusTooManyRequests, status)
	require.Nil(t, got, "neither reached cipher")
	limit.allowed = true
	cipher.Close()
	status, _ = ask(key)
	require.Equal(t, http.StatusBadGateway, status)
}
