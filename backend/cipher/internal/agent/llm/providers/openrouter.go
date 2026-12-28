package providers

import (
	"cmp"
	"context"
	"fmt"
	"regexp"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/httpclient"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"
)

const openRouterResponsesPath = "/api/v1/responses"

type openRouterClient struct {
	httpClient *transport.Client
}

type openRouterReq struct {
	Model           string                `json:"model"`
	Input           []openRouterInputItem `json:"input"`
	Tools           []openAITool          `json:"tools,omitempty"`
	ToolChoice      any                   `json:"tool_choice,omitempty"`
	Temperature     float32               `json:"temperature,omitempty"`
	MaxOutputTokens int                   `json:"max_output_tokens,omitempty"`
	Metadata        map[string]string     `json:"metadata,omitempty"`
	Stream          bool                  `json:"stream,omitempty"`
	Provider        *openRouterRouting    `json:"provider,omitempty"`
	Reasoning       *responsesReasoning   `json:"reasoning,omitempty"`
}

// openRouterRouting limits which providers OpenRouter may pass a request to.
type openRouterRouting struct {
	ZDR            bool   `json:"zdr"` // zero data retention
	DataCollection string `json:"data_collection"`
}

type openRouterInputItem struct {
	Type      string                   `json:"type"`
	Role      sharedModel.Role         `json:"role,omitempty"`
	ID        string                   `json:"id,omitempty"`
	Status    string                   `json:"status,omitempty"`
	Content   []openRouterContentBlock `json:"content,omitempty"`
	CallID    string                   `json:"call_id,omitempty"`
	Name      string                   `json:"name,omitempty"`
	Arguments string                   `json:"arguments,omitempty"`
	Output    string                   `json:"output,omitempty"`
}

type openRouterRes struct {
	responsesRes
	Error *responsesError `json:"error"`
}

type openRouterContentBlock struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
	// ImageURL is a picture as a data URL, for an input_image block.
	ImageURL string `json:"image_url,omitempty"`
	// CacheControl is passed through to the underlying provider. Anthropic models
	// served via OpenRouter honour it as a prompt-cache breakpoint; providers that
	// cache automatically ignore it. Either way the stable-prefix work is what
	// actually earns the hit.
	CacheControl *cacheControl `json:"cache_control,omitempty"`
}

// NewOpenRouterClientWithKey builds a client on a user's own key.
func NewOpenRouterClientWithKey(apiKey string) (llm.LLM, error) {
	if apiKey == "" {
		return nil, errs.New(errs.CodeInternalError, "no openrouter api key found")
	}

	engine := httpclient.NewHttpTransport("https://openrouter.ai")
	return &openRouterClient{httpClient: newProviderClient("openrouter", engine, jsonHeaders(apiKey))}, nil
}

func (c *openRouterClient) toOpenRouterReq(req sharedModel.ChatRequest) openRouterReq {
	out := openRouterReq{
		Model:           req.Model,
		Input:           toOpenRouterInput(req.Messages),
		Tools:           toOpenAITools(req.Tools),
		ToolChoice:      toOpenAIToolChoice(req.ToolChoice),
		Temperature:     responsesTemperature(req.Model, req.ReasoningEffort, req.Temperature),
		MaxOutputTokens: req.MaxTokens,
		Metadata:        req.Metadata,
		Stream:          req.Stream,
	}
	if req.ReasoningEffort != "" {
		out.Reasoning = &responsesReasoning{Effort: req.ReasoningEffort}
	}
	if req.NoRetention {
		out.Provider = &openRouterRouting{ZDR: true, DataCollection: "deny"}
	}
	return out
}

// toOpenRouterInput builds the input list. System content is emitted as
// role=system input items rather than hoisted into the top-level instructions
// string: a bare string has nowhere to hang a cache_control breakpoint, so with
// the old shape an Anthropic model served through OpenRouter could never cache
// its system prompt. Providers that cache automatically are unaffected.
func toOpenRouterInput(messages []sharedModel.AgentMessage) []openRouterInputItem {
	out := make([]openRouterInputItem, 0, len(messages))

	for i, msg := range messages {
		if msg.Role == sharedModel.RoleSystem {
			blocks := toOpenRouterContent(msg.Content, "input_text")
			if len(blocks) == 0 {
				continue
			}
			for j, block := range msg.Content {
				if j < len(blocks) && block.Cacheable {
					blocks[j].CacheControl = ephemeralCache()
				}
			}
			out = append(out, openRouterInputItem{
				Type:    "message",
				Role:    sharedModel.RoleSystem,
				Content: blocks,
			})
			continue
		}

		if msg.ToolResult != nil {
			callID := msg.ToolResult.ToolCallId
			out = append(out, openRouterInputItem{
				Type:   "function_call_output",
				ID:     openRouterHistoryID("fc_output", i, callID),
				CallID: callID,
				Output: llm.JoinText(msg.ToolResult.Content, "\n\n"),
			})
			continue
		}

		if len(msg.Content) > 0 {
			item := openRouterInputItem{
				Type:    "message",
				Role:    msg.Role,
				Content: toOpenRouterContent(msg.Content, "input_text"),
			}
			if msg.Role == sharedModel.RoleAssistant {
				item.ID = openRouterHistoryID("msg", i, "")
				item.Status = "completed"
				item.Content = toOpenRouterContent(msg.Content, "output_text")
			}
			for _, image := range msg.Images {
				item.Content = append(item.Content, openRouterContentBlock{Type: "input_image", ImageURL: imageURL(image)})
			}
			out = append(out, item)
		}

		for j, call := range msg.ToolCalls {
			out = append(out, openRouterInputItem{
				Type:      "function_call",
				ID:        openRouterHistoryID("fc", i+j, call.ID),
				CallID:    call.ID,
				Name:      call.Name,
				Arguments: cmp.Or(string(call.Arguments), "{}"),
			})
		}
	}

	return out
}

func toOpenRouterContent(blocks []sharedModel.ContentBlock, blockType string) []openRouterContentBlock {
	out := make([]openRouterContentBlock, 0, len(blocks))
	for _, block := range blocks {
		if block.Type != "text" || block.Text == "" {
			continue
		}
		out = append(out, openRouterContentBlock{
			Type: blockType,
			Text: block.Text,
		})
	}
	return out
}

var openRouterIDUnsafe = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

func openRouterHistoryID(prefix string, index int, fallback string) string {
	if fallback == "" {
		return fmt.Sprintf("%s_%d", prefix, index)
	}
	return prefix + "_" + openRouterIDUnsafe.ReplaceAllString(fallback, "_")
}

func (c *openRouterClient) Chat(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
) (*sharedModel.ChatResponse, error) {
	res, err := transport.Post[openRouterRes](ctx, c.httpClient, openRouterResponsesPath, nil, c.toOpenRouterReq(req))
	if err != nil {

		return nil, err
	}
	if res.Error != nil && res.Error.Message != "" {
		return nil, errs.New(errs.CodeInternalError, "openrouter: %s", res.Error.Message)
	}
	for i, item := range res.Output {
		res.Output[i].CallID = cmp.Or(item.CallID, item.ID)
	}
	return fromResponsesRes("openrouter", res.responsesRes)
}

func (c *openRouterClient) Stream(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
) <-chan sharedModel.StreamChunk {
	openRouterReq := c.toOpenRouterReq(req)
	openRouterReq.Stream = true
	return streamChunks(ctx, c.httpClient, openRouterResponsesPath, openRouterReq, responsesReader())
}
