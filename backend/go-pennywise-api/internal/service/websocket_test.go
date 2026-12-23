package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	ws "github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
)

func TestWebsocketOrigin(t *testing.T) {
	svc := NewWebsocketService(nil, []string{"https://app.example.com/"}).(*websocketService)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if conn, err := svc.upgrader.Upgrade(w, r, nil); err == nil {
			conn.Close()
		}
	}))
	defer server.Close()

	for _, tt := range []struct {
		name, origin string
		want         int
	}{
		{"no origin", "", http.StatusSwitchingProtocols},
		{"the web app", "https://app.example.com", http.StatusSwitchingProtocols},
		{"React Native sends the API's own address", server.URL, http.StatusSwitchingProtocols},
		{"another site", "https://evil.example.com", http.StatusForbidden},
		{"another site naming the API", "https://" + strings.TrimPrefix(server.URL, "http://") + ".evil.example.com", http.StatusForbidden},
		{"an opaque origin", "null", http.StatusForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			header := http.Header{}
			if tt.origin != "" {
				header.Set("Origin", tt.origin)
			}
			conn, res, _ := ws.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), header)
			if conn != nil {
				conn.Close()
			}
			require.NotNil(t, res)
			require.Equal(t, tt.want, res.StatusCode)
		})
	}
}
