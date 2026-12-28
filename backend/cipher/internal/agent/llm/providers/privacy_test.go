package providers

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/handler"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/stretchr/testify/require"
)

// Use a real transport. A fake LLM would miss the logs made on the way from
// the provider to the observer or chat handler, including echoed input.
func TestChatLogsExcludeProviderBodies(t *testing.T) {
	var logs bytes.Buffer
	original := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(original)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Header.Get("Accept") == "application/x-ndjson":
			fmt.Fprintln(w, `{"error":"private-stream-error"}`)
		case r.Header.Get("Authorization") != "":
			http.Error(w, "private-http-error", http.StatusBadRequest)
		default:
			fmt.Fprintln(w, `{"message":{"content":"private-answer"},"done":true}`)
		}
	}))
	defer server.Close()
	chat, err := NewUserOllamaClient(server.URL, "", server.Client(), 0)
	require.NoError(t, err)
	req := model.ChatRequest{Model: "test"}
	answer, err := chat.Chat(t.Context(), req, nil)
	require.NoError(t, err)
	require.Equal(t, "private-answer", answer.Message.Content[0].Text)

	other, err := NewUserOllamaClient(server.URL, "test", server.Client(), 0)
	require.NoError(t, err)
	_, err = other.Chat(t.Context(), req, nil)
	require.ErrorContains(t, err, "private-http-error")
	step := handler.ProcessStream(t.Context(), &req, chat.Stream(t.Context(), req, nil), handler.StreamHandler{})
	require.ErrorContains(t, step.Err, "private-stream-error")
	require.Contains(t, logs.String(), `"status":400`)
	require.NotContains(t, logs.String(), "private-")
}
