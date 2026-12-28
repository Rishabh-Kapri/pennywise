package providers

import (
	"testing"

	"github.com/stretchr/testify/require"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func TestTokenLimits(t *testing.T) {
	asked := sharedModel.ChatRequest{Model: "m", ContextWindow: 32768}
	options := (&ollamaClient{}).toOllamaReq(asked).Options
	require.Equal(t, 32768, options["num_ctx"])
	require.NotContains(t, options, "num_predict", "no limit unless one is set")
	require.Equal(t, defaultContextWindow, (&ollamaClient{}).toOllamaReq(sharedModel.ChatRequest{}).Options["num_ctx"])
	// One size for every step, or Ollama reloads the model between them.
	require.Equal(t, 65536, (&ollamaClient{contextWindow: 65536}).toOllamaReq(asked).Options["num_ctx"])

	require.Equal(t, unlimitedTokens, (&anthropicClient{}).toAnthropicReq(asked).MaxTokens)
	asked.MaxTokens = 300
	require.Equal(t, 300, (&anthropicClient{}).toAnthropicReq(asked).MaxTokens)
	require.Equal(t, 300, (&ollamaClient{}).toOllamaReq(asked).Options["num_predict"])
}
