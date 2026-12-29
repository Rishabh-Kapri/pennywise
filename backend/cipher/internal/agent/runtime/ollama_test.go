package agent

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm/providers"
)

// A chat on the owner's own server: the model thinks, asks for a tool, gets its
// result and answers, all streamed.
func TestRunOnOllama(t *testing.T) {
	var requests []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		requests = append(requests, body)
		if len(requests) == 1 {
			fmt.Fprintln(w, `{"model":"local","message":{"role":"assistant","thinking":"I need the total."},"done":false}`)
			fmt.Fprintln(w, `{"model":"local","message":{"role":"assistant","content":"","tool_calls":[{"function":{"name":"summarize_money","arguments":{"group_by":"category"}}}]},"done":false}`)
			fmt.Fprintln(w, `{"model":"local","message":{"role":"assistant","content":""},"done":true,"done_reason":"stop","prompt_eval_count":10,"eval_count":5}`)
			return
		}
		fmt.Fprintln(w, `{"model":"local","message":{"role":"assistant","content":"You spent "},"done":false}`)
		fmt.Fprintln(w, `{"model":"local","message":{"role":"assistant","content":"₹500."},"done":true,"done_reason":"stop","prompt_eval_count":20,"eval_count":5}`)
	}))
	defer server.Close()
	client, err := providers.NewUserOllamaClient(server.URL, "", server.Client(), 0)
	require.NoError(t, err)

	req := ask("How much did I spend?")
	req.Provider, req.Model, req.Stream = "ollama", "local", true
	res, err := newTestAgent(t, client, Config{}, "summarize_money").Run(testContext(t), req, SystemPrompt{Static: "You are Penny."})
	require.NoError(t, err)
	require.Equal(t, "You spent ₹500.", res.Message.Content[0].Text)
	require.True(t, res.Usage.Available, "or its token counts are left out of traces")
	require.Equal(t, 25, res.Usage.TotalTokens)

	require.Len(t, requests, 2)
	require.Equal(t, "local", requests[0]["model"])
	require.Len(t, requests[0]["tools"], 1)
	messages := requests[1]["messages"].([]any)
	last := messages[len(messages)-1].(map[string]any)
	require.Equal(t, "tool", last["role"])
	require.Equal(t, "summarize_money", last["tool_name"])
}
