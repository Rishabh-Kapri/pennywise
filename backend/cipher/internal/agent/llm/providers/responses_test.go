package providers

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/stretchr/testify/require"
)

// The two providers share a response shape but not these parts of it.
func TestResponsesChatDiffersByProvider(t *testing.T) {
	const toolCall = `{"status":"completed","output":[{"type":"function_call","id":"fc_1","name":"lookup","arguments":"{}"}],
		"usage":{"input_tokens":10,"output_tokens":4,"total_tokens":20,"cost":0.5}}`
	chat := func(t *testing.T, openRouter bool, body string) (*sharedModel.ChatResponse, error) {
		t.Helper()
		engine := &fakeTransport{body: []byte(body)}
		var client llm.LLM = newResponsesClient("openai", engine, "")
		if openRouter {
			client = newTestOpenRouterClient(engine)
		}
		return client.Chat(context.Background(), userSays("m", "hi"), nil)
	}

	t.Run("openai", func(t *testing.T) {
		res, err := chat(t, false, toolCall)
		require.NoError(t, err)
		require.Empty(t, res.Message.ToolCalls[0].ID)
		require.Equal(t, sharedModel.Usage{Available: true, InputTokens: 10, OutputTokens: 4, TotalTokens: 20}, res.Usage)

		// Lumo sends its error as plain text: it must not break the decoding.
		_, err = chat(t, false, `{"error":"daily quota reached"}`)
		require.ErrorContains(t, err, "openai: no output returned")
	})

	t.Run("openrouter", func(t *testing.T) {
		res, err := chat(t, true, toolCall)
		require.NoError(t, err)
		require.Equal(t, "fc_1", res.Message.ToolCalls[0].ID)
		require.Equal(t, 0.5, *res.Usage.Cost)

		_, err = chat(t, true, `{"error":{"message":"no credits"}}`)
		require.ErrorContains(t, err, "openrouter: no credits")
	})
}
