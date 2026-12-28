package providers

import (
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/stretchr/testify/require"
)

// systemThenUser has a static, cacheable system block and a dynamic one.
var systemThenUser = []sharedModel.AgentMessage{
	{
		Role: sharedModel.RoleSystem,
		Content: []sharedModel.ContentBlock{
			{Type: "text", Text: "static instructions", Cacheable: true},
			{Type: "text", Text: "today is 2026-07-27"},
		},
	},
	llm.TextMessage(sharedModel.RoleUser, "hello"),
}

// The static half of the system prompt must carry a cache breakpoint and the
// dynamic half must not — a breakpoint after the volatile block would cache
// content that changes daily, which never hits.
func TestAnthropicSystemBlocksCarryCacheBreakpoint(t *testing.T) {
	client := &anthropicClient{}

	req := client.toAnthropicReq(sharedModel.ChatRequest{Model: "claude-sonnet-4-6", Messages: systemThenUser})

	require.Len(t, req.System, 2)
	require.NotNil(t, req.System[0].CacheControl)
	require.Equal(t, "ephemeral", req.System[0].CacheControl.Type)
	require.Nil(t, req.System[1].CacheControl)
}

// Tools render before the system prompt, so the breakpoint belongs on the last
// tool to cache the whole array.
func TestAnthropicToolsCarryCacheBreakpointOnLastTool(t *testing.T) {
	tools := toAnthropicTools([]sharedModel.ToolDefiniton{
		{Name: "get_today"},
		{Name: "get_budget_info"},
		{Name: "execute_sql"},
	})

	require.Len(t, tools, 3)
	require.Nil(t, tools[0].CacheControl)
	require.Nil(t, tools[1].CacheControl)
	require.NotNil(t, tools[2].CacheControl)
}

func TestAnthropicToolsWithNoToolsIsEmpty(t *testing.T) {
	require.Empty(t, toAnthropicTools(nil))
}

func TestAnthropicUsageCarriesCacheCounters(t *testing.T) {
	usage := toModelUsage(&anthropicUsage{
		InputTokens:              100,
		OutputTokens:             50,
		CacheReadInputTokens:     900,
		CacheCreationInputTokens: 20,
	})

	require.Equal(t, 900, usage.CacheReadTokens)
	require.Equal(t, 20, usage.CacheWriteTokens)
	// Input counts cached tokens too, as the other providers do.
	require.Equal(t, 1020, usage.InputTokens)
	require.Equal(t, 1070, usage.TotalTokens)
}

// OpenRouter has no instructions string any more: system content is an input
// item so it can carry a breakpoint for Anthropic models served through it.
func TestOpenRouterSystemInputCarriesCacheBreakpoint(t *testing.T) {
	input := toOpenRouterInput(systemThenUser)

	require.Len(t, input, 2)
	system := input[0]
	require.Equal(t, sharedModel.RoleSystem, system.Role)
	require.Len(t, system.Content, 2)
	require.NotNil(t, system.Content[0].CacheControl)
	require.Equal(t, "ephemeral", system.Content[0].CacheControl.Type)
	require.Nil(t, system.Content[1].CacheControl)
}

// The Responses API caches automatically; prompt_cache_key only pins a
// conversation to a consistent cache, so it must follow the conversation id.
func TestOpenAIRequestCarriesPromptCacheKey(t *testing.T) {
	req := userSays("gpt-4o", "hello")
	req.Metadata = map[string]string{"conversationId": "conv-123"}

	require.Equal(t, "conv-123", (&openAIClient{}).toOpenAIReq(req).PromptCacheKey)
}
