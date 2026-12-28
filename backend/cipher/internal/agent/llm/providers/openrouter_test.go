package providers

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"

	"github.com/stretchr/testify/require"
)

const openRouterTestModel = "anthropic/claude-haiku-4.5"

func newTestOpenRouterClient(engine *fakeTransport) *openRouterClient {
	return &openRouterClient{httpClient: newProviderClient("openrouter", engine, nil)}
}

func openRouterEvents(data ...string) []transport.SSEEvent {
	events := make([]transport.SSEEvent, 0, len(data))
	for _, d := range data {
		events = append(events, transport.SSEEvent{Data: []byte(d)})
	}
	return events
}

func TestOpenRouterChatUsesResponsesAPIAndNormalizesToolCalls(t *testing.T) {
	body, err := json.Marshal(responsesRes{
		ID:     "resp_1",
		Model:  openRouterTestModel,
		Status: "completed",
		Output: []responsesItem{
			{Type: "function_call", ID: "fc_1", CallID: "call_1", Name: "get_today", Arguments: "{}"},
		},
		Usage: &responsesUsage{PromptTokens: 10, CompletionTokens: 3, TotalTokens: 13},
	})
	require.NoError(t, err)
	engine := &fakeTransport{body: body}

	res, err := newTestOpenRouterClient(engine).Chat(context.Background(), sharedModel.ChatRequest{
		Model:    openRouterTestModel,
		Messages: llm.Prompt("system prompt", "today?"),
		Tools: []sharedModel.ToolDefiniton{
			{Name: "get_today", Description: "Get today's date", InputSchema: sharedModel.ToolSchema{Type: "object"}},
		},
		ToolChoice: []sharedModel.ToolChoice{{Type: sharedModel.ToolChoiceAuto}},
		MaxTokens:  256,
	}, nil)
	require.NoError(t, err)

	require.Equal(t, openRouterResponsesPath, engine.req.Path)
	require.IsType(t, openRouterReq{}, engine.req.Payload)
	payload := engine.req.Payload.(openRouterReq)
	// System content is now an input item rather than the instructions string, so
	// a cache breakpoint can be attached to it.
	require.Len(t, payload.Input, 2)
	system, user := payload.Input[0], payload.Input[1]
	require.Equal(t, sharedModel.RoleSystem, system.Role)
	require.Equal(t, "system prompt", system.Content[0].Text)
	require.Equal(t, "message", user.Type)
	require.Equal(t, "input_text", user.Content[0].Type)
	require.Len(t, payload.Tools, 1)
	require.Equal(t, "get_today", payload.Tools[0].Name)

	require.Equal(t, sharedModel.StopReasonToolUse, res.StopReason)
	require.Len(t, res.Message.ToolCalls, 1)
	require.Equal(t, "call_1", res.Message.ToolCalls[0].ID)
	require.Equal(t, 10, res.Usage.InputTokens)
}

func TestOpenRouterStreamProcessesResponsesToolEvents(t *testing.T) {
	engine := &fakeTransport{events: openRouterEvents(
		`{"type":"response.created","response":{"id":"resp_1","object":"response","status":"in_progress"}}`,
		`{"type":"response.output_item.added","response_id":"resp_1","output_index":1,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"get_today","arguments":""}}`,
		`{"type":"response.function_call_arguments.delta","response_id":"resp_1","output_index":1,"delta":"{\"scope\""}`,
		`{"type":"response.function_call_arguments.delta","response_id":"resp_1","output_index":1,"delta":":\"today\"}"}`,
		`{"type":"response.function_call_arguments.done","response_id":"resp_1","output_index":1,"arguments":"{\"scope\":\"today\"}"}`,
		`{"type":"response.done","response":{"id":"resp_1","object":"response","status":"completed","usage":{"input_tokens":9,"output_tokens":4,"total_tokens":13}}}`,
		`[DONE]`,
	)}

	step := streamAll(newTestOpenRouterClient(engine), userSays(openRouterTestModel, "today?"))

	require.Equal(t, openRouterResponsesPath, engine.req.Path)
	require.IsType(t, openRouterReq{}, engine.req.Payload)
	require.True(t, engine.req.Payload.(openRouterReq).Stream)
	require.Equal(t, sharedModel.StopReasonToolUse, step.StopReason)
	require.Len(t, step.ToolCalls, 1)
	require.Equal(t, `{"scope":"today"}`, string(step.ToolCalls[0].Arguments))
	require.Equal(t, 13, step.Usage.TotalTokens)
}

func TestOpenRouterStreamProcessesContentPartDelta(t *testing.T) {
	engine := &fakeTransport{events: openRouterEvents(
		`{"type":"response.created","response":{"id":"resp_1","object":"response","status":"in_progress"}}`,
		`{"type":"response.content_part.delta","response_id":"resp_1","output_index":0,"content_index":0,"delta":"Hel"}`,
		`{"type":"response.content_part.delta","response_id":"resp_1","output_index":0,"content_index":0,"delta":"lo"}`,
		`{"type":"response.done","response":{"id":"resp_1","object":"response","status":"completed","usage":{"input_tokens":2,"output_tokens":1,"total_tokens":3}}}`,
	)}

	step := streamAll(newTestOpenRouterClient(engine), userSays(openRouterTestModel, "hello"))

	require.Equal(t, sharedModel.StopReasonEndTurn, step.StopReason)
	require.Equal(t, "Hello", step.Text)
}
