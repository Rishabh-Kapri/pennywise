package handler

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestMemoryProxySaysWhoAsksItself(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var got *http.Request
	var body string
	cipher := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got, body = r, string(b)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer cipher.Close()
	handle, err := MemoryProxy(cipher.URL, "ours")
	require.NoError(t, err)
	user, budget := uuid.New(), uuid.New()
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(utils.WithBudgetID(utils.WithUserID(c.Request.Context(), user), budget))
	})
	router.PUT("/api/memory/:id", handle)
	api := httptest.NewServer(router)
	defer api.Close()

	ask := func() (int, string) {
		req, _ := http.NewRequest(http.MethodPut, api.URL+"/api/memory/1", strings.NewReader(`{"categoryId":null}`))
		for name, value := range map[string]string{
			"Content-Type": "application/json", "Authorization": "Bearer theirs", "Cookie": "session=1",
			utils.HeaderInternalToken: "made up", utils.HeaderUserID: "made up", utils.HeaderBudgetID: "made up",
		} {
			req.Header.Set(name, value)
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	status, answer := ask()
	require.Equal(t, http.StatusOK, status)
	require.JSONEq(t, `{"ok":true}`, answer)
	require.Equal(t, "/api/memory/1", got.URL.Path)
	require.Equal(t, `{"categoryId":null}`, body)
	require.Equal(t, "ours", got.Header.Get(utils.HeaderInternalToken))
	require.Equal(t, user.String(), got.Header.Get(utils.HeaderUserID))
	require.Equal(t, budget.String(), got.Header.Get(utils.HeaderBudgetID))
	require.Empty(t, got.Header.Get("Cookie"))
	require.Empty(t, got.Header.Get("Authorization"))

	cipher.Close()
	status, answer = ask()
	require.Equal(t, http.StatusBadGateway, status)
	require.Contains(t, answer, "couldn't look at its memory")
}
