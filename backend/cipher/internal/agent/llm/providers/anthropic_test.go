package providers

import (
	"context"
	"encoding/json"
	"testing"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"

	"github.com/stretchr/testify/require"
)

// anthropicStream runs one streamed call against events and returns its chunks
// and the request sent.
func anthropicStream(t *testing.T, events ...string) ([]sharedModel.StreamChunk, *transport.Request) {
	t.Helper()
	engine := &fakeTransport{}
	for _, data := range events {
		var event struct{ Type string }
		require.NoError(t, json.Unmarshal([]byte(data), &event))
		engine.events = append(engine.events, transport.SSEEvent{Event: event.Type, Data: []byte(data)})
	}
	client := &anthropicClient{httpClient: newProviderClient("anthropic", engine, nil)}
	var chunks []sharedModel.StreamChunk
	for chunk := range client.Stream(context.Background(), userSays("claude-sonnet-4-6", "hello"), nil) {
		chunks = append(chunks, chunk)
	}
	return chunks, engine.req
}

func chunkTypes(chunks []sharedModel.StreamChunk) []sharedModel.ChunkEvent {
	types := make([]sharedModel.ChunkEvent, 0, len(chunks))
	for _, chunk := range chunks {
		types = append(types, chunk.Type)
	}
	return types
}

func TestAnthropicStreamTextAndUsage(t *testing.T) {
	chunks, req := anthropicStream(t,
		`{"type":"message_start","message":{"id":"msg_1","model":"claude-sonnet-4-6","usage":{"input_tokens":12,"output_tokens":1}}}`,
		`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hel"}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"lo"}}`,
		`{"type":"content_block_stop","index":0}`,
		`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":7}}`,
		`{"type":"message_stop"}`,
	)

	require.Equal(t, []sharedModel.ChunkEvent{
		sharedModel.ChunkEventStarted,
		sharedModel.ChunkEventText,
		sharedModel.ChunkEventText,
		sharedModel.ChunkEventToolCall,
		sharedModel.ChunkEventCompleted,
	}, chunkTypes(chunks))
	require.Equal(t, "Hel", chunks[1].Text)
	require.Equal(t, "lo", chunks[2].Text)
	usage := chunks[4].Usage
	require.Equal(t, 12, usage.InputTokens)
	require.Equal(t, 7, usage.OutputTokens)
	require.Equal(t, 19, usage.TotalTokens)

	require.IsType(t, anthropicReq{}, req.Payload)
	require.True(t, req.Payload.(anthropicReq).Stream)
}

func TestAnthropicStreamToolUse(t *testing.T) {
	chunks, _ := anthropicStream(t,
		`{"type":"message_start","message":{"id":"msg_1","model":"claude-sonnet-4-6","usage":{"input_tokens":20,"output_tokens":1}}}`,
		`{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"toolu_123","name":"get_budget_info","input":{}}}`,
		`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"scope\""}}`,
		`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":":\"summary\"}"}}`,
		`{"type":"content_block_stop","index":1}`,
		`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":9}}`,
		`{"type":"message_stop"}`,
	)

	require.Equal(t, []sharedModel.ChunkEvent{
		sharedModel.ChunkEventStarted,
		sharedModel.ChunkEventToolCallStart,
		sharedModel.ChunkEventToolCallDelta,
		sharedModel.ChunkEventToolCallDelta,
		sharedModel.ChunkEventToolCall,
		sharedModel.ChunkEventCompleted,
	}, chunkTypes(chunks))
	start := chunks[1]
	require.Equal(t, "toolu_123", start.ToolCallID)
	require.Equal(t, "get_budget_info", start.ToolName)
	require.Equal(t, 1, start.OutputIndex)
	require.Equal(t, `{"scope"`, chunks[2].ToolArgsDelta)
	require.Equal(t, `:"summary"}`, chunks[3].ToolArgsDelta)
	require.Equal(t, 1, chunks[4].OutputIndex)
}
