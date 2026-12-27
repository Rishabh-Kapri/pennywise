package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/agent/llm"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/httpclient"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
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
	Reasoning       *openRouterReasoning  `json:"reasoning,omitempty"`
	Provider        *openRouterRouting    `json:"provider,omitempty"`
}

// openRouterRouting limits which providers OpenRouter may pass a request to.
type openRouterRouting struct {
	ZDR            bool   `json:"zdr"` // zero data retention
	DataCollection string `json:"data_collection"`
}

type openRouterReasoning struct {
	Effort string `json:"effort,omitempty"`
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

type openRouterContentBlock struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
	// ImageURL is a picture as a data URL, for an input_image block.
	ImageURL string `json:"image_url,omitempty"`
	// CacheControl is passed through to the underlying provider. Anthropic models
	// served via OpenRouter honour it as a prompt-cache breakpoint; providers that
	// cache automatically ignore it. Either way the stable-prefix work is what
	// actually earns the hit.
	CacheControl *openRouterCacheControl `json:"cache_control,omitempty"`
}

type openRouterCacheControl struct {
	Type string `json:"type"`
}

type openRouterRes struct {
	ID                string                   `json:"id"`
	Model             string                   `json:"model"`
	Output            []openRouterOutputItem   `json:"output"`
	Usage             *openRouterUsage         `json:"usage"`
	Status            string                   `json:"status"`
	IncompleteDetails *openAIIncompleteDetails `json:"incomplete_details,omitempty"`
	Error             *openRouterError         `json:"error,omitempty"`
}

type openRouterOutputItem struct {
	ID        string                   `json:"id"`
	Type      string                   `json:"type"`
	Status    string                   `json:"status,omitempty"`
	Role      sharedModel.Role         `json:"role,omitempty"`
	Content   []openRouterContentBlock `json:"content,omitempty"`
	CallID    string                   `json:"call_id,omitempty"`
	Name      string                   `json:"name,omitempty"`
	Arguments string                   `json:"arguments,omitempty"`
}

type openRouterUsage struct {
	InputTokens         int                    `json:"input_tokens"`
	OutputTokens        int                    `json:"output_tokens"`
	TotalTokens         int                    `json:"total_tokens"`
	PromptTokens        int                    `json:"prompt_tokens"`
	CompletionTokens    int                    `json:"completion_tokens"`
	InputTokensDetails  openRouterTokenDetails `json:"input_tokens_details"`
	PromptTokensDetails openRouterTokenDetails `json:"prompt_tokens_details"`
	// Cost is what the call cost in OpenRouter credits (US dollars), when
	// OpenRouter reports it.
	Cost *float64 `json:"cost"`
}

// openRouterTokenDetails covers both spellings OpenRouter returns depending on
// which upstream API shape the model is served through.
type openRouterTokenDetails struct {
	CachedTokens int `json:"cached_tokens"`
}

type openRouterError struct {
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

type openRouterStreamEvent struct {
	Type        string               `json:"type"`
	Response    openRouterRes        `json:"response"`
	OutputIndex int                  `json:"output_index"`
	Item        openRouterOutputItem `json:"item"`
	Delta       string               `json:"delta"`
	Arguments   string               `json:"arguments"`
	Error       *openRouterError     `json:"error,omitempty"`
}

// NewOpenRouterClientWithKey builds a client on a user's own key.
func NewOpenRouterClientWithKey(apiKey string) (llm.LLM, error) {
	if apiKey == "" {
		return nil, errs.New(errs.CodeInternalError, "no openrouter api key found")
	}

	headers := map[string][]string{
		"content-type":  {"application/json"},
		"Authorization": {fmt.Sprintf("Bearer %s", apiKey)},
	}

	httpTransport := httpclient.NewHttpTransport("https://openrouter.ai")

	return &openRouterClient{
		httpClient: transport.NewClient(
			"openrouter",
			httpTransport,
			transport.WithDefaultHeaders(headers),
			transport.WithPropagateInternalHeaders(false),
		),
	}, nil
}

func (c *openRouterClient) toOpenRouterReq(req sharedModel.ChatRequest) openRouterReq {
	input := toOpenRouterInput(req.Messages)
	out := openRouterReq{
		Model:           req.Model,
		Input:           input,
		Tools:           toOpenAITools(req.Tools),
		ToolChoice:      toOpenAIToolChoice(req.ToolChoice),
		Temperature:     responsesTemperature(req.Model, req.ReasoningEffort, req.Temperature),
		MaxOutputTokens: req.MaxTokens,
		Metadata:        req.Metadata,
		Stream:          req.Stream,
	}
	if req.ReasoningEffort != "" {
		out.Reasoning = &openRouterReasoning{Effort: req.ReasoningEffort}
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
					blocks[j].CacheControl = &openRouterCacheControl{Type: "ephemeral"}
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
				Output: contentBlocksText(msg.ToolResult.Content),
			})
			continue
		}

		if len(msg.Content) > 0 {
			contentType := "input_text"
			item := openRouterInputItem{
				Type:    "message",
				Role:    msg.Role,
				Content: toOpenRouterContent(msg.Content, contentType),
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
			callID := call.ID
			out = append(out, openRouterInputItem{
				Type:      "function_call",
				ID:        openRouterHistoryID("fc", i+j, callID),
				CallID:    callID,
				Name:      call.Name,
				Arguments: openRouterArguments(call.Arguments),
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

func openRouterArguments(args json.RawMessage) string {
	if len(args) == 0 {
		return "{}"
	}
	return string(args)
}

func openRouterHistoryID(prefix string, index int, fallback string) string {
	if fallback == "" {
		return fmt.Sprintf("%s_%d", prefix, index)
	}

	var b strings.Builder
	for _, r := range fallback {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '_' || r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return fmt.Sprintf("%s_%d", prefix, index)
	}
	return fmt.Sprintf("%s_%s", prefix, b.String())
}

func (c *openRouterClient) fromOpenRouterRes(res openRouterRes) (sharedModel.ChatResponse, error) {
	if res.Error != nil && res.Error.Message != "" {
		return sharedModel.ChatResponse{}, errs.New(errs.CodeInternalError, "openrouter: %s", res.Error.Message)
	}
	if len(res.Output) == 0 {
		return sharedModel.ChatResponse{}, errs.New(errs.CodeInternalError, "openrouter: no output returned")
	}

	content := make([]sharedModel.ContentBlock, 0)
	toolCalls := make([]sharedModel.ToolCall, 0)
	for _, output := range res.Output {
		switch output.Type {
		case "message":
			for _, item := range output.Content {
				if item.Type == "output_text" && item.Text != "" {
					content = append(content, sharedModel.ContentBlock{Type: "text", Text: item.Text})
				}
			}
		case "function_call":
			toolCalls = append(toolCalls, sharedModel.ToolCall{
				ID:        openRouterCallID(output),
				Name:      output.Name,
				Arguments: json.RawMessage(openRouterArguments(json.RawMessage(output.Arguments))),
			})
		}
	}

	return sharedModel.ChatResponse{
		ID:    res.ID,
		Model: res.Model,
		Message: sharedModel.AgentMessage{
			Role:      sharedModel.RoleAssistant,
			Content:   content,
			ToolCalls: toolCalls,
		},
		Usage:       toOpenRouterUsage(res.Usage),
		StopReason:  toOpenRouterStopReason(res),
		RawProvider: res,
	}, nil
}

func openRouterCallID(item openRouterOutputItem) string {
	if item.CallID != "" {
		return item.CallID
	}
	return item.ID
}

func toOpenRouterUsage(usage *openRouterUsage) sharedModel.Usage {
	if usage == nil {
		return sharedModel.Usage{}
	}
	inputTokens := usage.InputTokens
	if inputTokens == 0 {
		inputTokens = usage.PromptTokens
	}

	outputTokens := usage.OutputTokens
	if outputTokens == 0 {
		outputTokens = usage.CompletionTokens
	}

	totalTokens := usage.TotalTokens
	if totalTokens == 0 {
		totalTokens = inputTokens + outputTokens
	}

	cachedTokens := usage.InputTokensDetails.CachedTokens
	if cachedTokens == 0 {
		cachedTokens = usage.PromptTokensDetails.CachedTokens
	}

	return sharedModel.Usage{
		Available:       true,
		InputTokens:     inputTokens,
		OutputTokens:    outputTokens,
		TotalTokens:     totalTokens,
		CacheReadTokens: cachedTokens,
		Cost:            usage.Cost,
	}
}

func toOpenRouterStopReason(res openRouterRes) sharedModel.StopReason {
	for _, output := range res.Output {
		if output.Type == "function_call" {
			return sharedModel.StopReasonToolUse
		}
	}

	if res.IncompleteDetails != nil && res.IncompleteDetails.Reason == "max_output_tokens" {
		return sharedModel.StopReasonMaxTokens
	}

	switch res.Status {
	case "completed":
		return sharedModel.StopReasonEndTurn
	case "incomplete":
		return sharedModel.StopReasonMaxTokens
	default:
		return sharedModel.StopReasonError
	}
}

func (c *openRouterClient) Chat(ctx context.Context, req sharedModel.ChatRequest, conversationID *string) (*sharedModel.ChatResponse, error) {
	log := logger.Logger(ctx)
	openRouterReq := c.toOpenRouterReq(req)
	res, err := transport.Post[openRouterRes](ctx, c.httpClient, openRouterResponsesPath, nil, openRouterReq)
	if err != nil {
		log.Error("error while sending openrouter /api/v1/responses", "error", err)
		return nil, err
	}

	chatRes, err := c.fromOpenRouterRes(res)
	if err != nil {
		return nil, err
	}

	return &chatRes, nil
}

func (c *openRouterClient) Stream(ctx context.Context, req sharedModel.ChatRequest, conversationID *string) <-chan sharedModel.StreamChunk {
	payload := c.toOpenRouterReq(req)
	payload.Stream = true
	return streamResponses(ctx, c.httpClient, openRouterResponsesPath, payload)
}
