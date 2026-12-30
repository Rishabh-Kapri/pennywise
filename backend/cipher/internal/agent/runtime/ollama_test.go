package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm/providers"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/tools"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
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
	asked := messages[len(messages)-2].(map[string]any)
	require.Equal(t, "I need the total.", asked["thinking"], "or it starts over after each call")
}

// A result too long for the window mustn't push the question out of it.
func TestRunFitsTheWindow(t *testing.T) {
	client := &scriptedLLM{responses: []sharedModel.ChatResponse{toolUseResponse("1", "list"), endTurnResponse("Done.")}}
	a := newTestAgent(t, client, Config{Names: func(context.Context) (string, error) { return "Accounts: Suresh salary", nil }})
	a.Tools.RegisterTool(longTool{failingTool{name: "list"}})
	local := llm.NewObservedLLM(client, a.Telemetry, llm.LocalProvider).WithContextWindow(8000)
	a.LLMResolver = scriptedResolver{client: local}
	_, err := a.Run(testContext(t), ask("How much on food?"), SystemPrompt{Static: "You are Penny."})
	require.NoError(t, err)
	sent := client.requests[1].Messages
	require.Equal(t, "How much on food?", sent[1].Content[0].Text)
	require.Contains(t, sent[0].Content[1].Text, "Suresh salary")
	result := sent[len(sent)-1].ToolResult.Content[0].Text
	require.Contains(t, result, "cut here")
	require.Less(t, len(result), 20000)

	// Elsewhere the names aren't listed for it.
	client.calls, client.requests = 0, nil
	a.LLMResolver = scriptedResolver{client: llm.NewObservedLLM(client, a.Telemetry, "cloud")}
	_, err = a.Run(testContext(t), ask("How much on food?"), SystemPrompt{Static: "You are Penny."})
	require.NoError(t, err)
	require.Len(t, client.requests[0].Messages[0].Content, 1)
}

type longTool struct{ failingTool }

func (longTool) Execute(_ context.Context, call sharedModel.ToolCall) (*sharedModel.ToolResult, error) {
	return &sharedModel.ToolResult{ToolCallId: call.ID, Name: call.Name, Content: llm.TextBlocks(strings.Repeat("Groceries 1234\n", 5000))}, nil
}

func TestToolErrorsSayWhatTheModelCanDo(t *testing.T) {
	require.Equal(t, `There is no category called "x". Correct this and call the tool again.`,
		toolErrorText(errs.Wrap(errs.CodeToolExecuteFail, "tool execution failed", &tools.InputError{Message: `There is no category called "x".`})))
	require.Contains(t, toolErrorText(errs.Wrap(errs.CodeToolExecuteFail, "x", errs.New(errs.CodeInvalidArgument, "from is after to"))), "from is after to")
	hidden := toolErrorText(errs.Wrap(errs.CodeToolExecuteFail, "x", errors.New("dial tcp 10.0.0.1")))
	require.NotContains(t, hidden, "10.0.0.1")
	require.Contains(t, hidden, "Don't guess")
}

// The same when the answer isn't streamed.
func TestOllamaReasoningWithoutStreaming(t *testing.T) {
	var requests []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		requests = append(requests, body)
		if len(requests) == 1 {
			fmt.Fprintln(w, `{"message":{"role":"assistant","thinking":"I need the total.","tool_calls":[{"function":{"name":"x","arguments":{}}}]},"done":true,"done_reason":"stop"}`)
			return
		}
		fmt.Fprintln(w, `{"message":{"role":"assistant","content":"Done."},"done":true,"done_reason":"stop"}`)
	}))
	defer server.Close()
	client, err := providers.NewUserOllamaClient(server.URL, "", server.Client(), 0)
	require.NoError(t, err)
	_, err = newTestAgent(t, client, Config{}, "x").Run(testContext(t), ask("How much?"), SystemPrompt{})
	require.NoError(t, err)
	messages := requests[1]["messages"].([]any)
	require.Equal(t, "I need the total.", messages[len(messages)-2].(map[string]any)["thinking"])
}
