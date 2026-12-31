package providers

import (
	"encoding/json"
	"testing"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/stretchr/testify/require"
)

// A client that drops a picture leaves the model to make up what was in it.
func TestEveryProviderSendsPictures(t *testing.T) {
	messages := []sharedModel.AgentMessage{{
		Role: sharedModel.RoleUser, Content: []sharedModel.ContentBlock{{Type: "text", Text: "read"}}, Images: []string{"/9j/abc", "iVBORabc"},
	}}
	for name, sent := range map[string]any{
		"openai":     toOpenAIInput(messages),
		"openrouter": toOpenRouterInput(messages),
		"anthropic":  toAnthropicImages(messages[0].Images),
		"ollama":     toOllamaMessages(messages),
	} {
		body, err := json.Marshal(sent)
		require.NoError(t, err)
		require.Contains(t, string(body), "/9j/abc", name)
		require.Contains(t, string(body), "iVBORabc", name)
	}
	body, _ := json.Marshal(toOpenAIInput(messages))
	require.JSONEq(t, `[{"role":"user","content":[{"type":"input_image","image_url":"data:image/jpeg;base64,/9j/abc"},
		{"type":"input_image","image_url":"data:image/png;base64,iVBORabc"},{"type":"input_text","text":"read"}]}]`, string(body))
	body, _ = json.Marshal(toAnthropicImages([]string{"/9j/abc"}))
	require.JSONEq(t, `[{"type":"image","source":{"type":"base64","media_type":"image/jpeg","data":"/9j/abc"}}]`, string(body))
	messages[0].Images = nil
	body, _ = json.Marshal(toOpenAIInput(messages))
	require.JSONEq(t, `[{"role":"user","content":"read"}]`, string(body))
}
