package middleware

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// A line must arrive while the handler is still busy with the next one.
func TestETagLetsAStreamThrough(t *testing.T) {
	gin.SetMode(gin.TestMode)
	read := make(chan struct{})
	router := gin.New()
	router.Use(ServerTiming(), ETagMiddleware())
	router.POST("/lines", func(c *gin.Context) {
		c.Header("Content-Type", streamType)
		_, _ = c.Writer.Write([]byte("one\n"))
		c.Writer.Flush()
		select {
		case <-read:
		case <-c.Request.Context().Done():
		}
		_, _ = c.Writer.Write([]byte("two\n"))
	})
	server := httptest.NewServer(router)
	defer server.Close()
	ctx := t.Context()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/lines", nil)
	require.NoError(t, err)
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	lines := bufio.NewScanner(res.Body)
	require.True(t, lines.Scan())
	require.Equal(t, "one", lines.Text())
	close(read)
	require.True(t, lines.Scan())
	require.Equal(t, "two", lines.Text())
	require.False(t, lines.Scan(), "nothing is sent twice")
}
