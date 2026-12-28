package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/httpclient"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"
)

const openAIResponsesPath = "/v1/responses"

type openAIClient struct {
	httpClient *transport.Client
}

type openAIReq struct {
	Model           string              `json:"model"`
	Input           []openAIInput       `json:"input"`
	Tools           []openAITool        `json:"tools,omitempty"`
	ToolChoice      any                 `json:"tool_choice,omitempty"`
	Temperature     float32             `json:"temperature,omitempty"`
	MaxOutputTokens int                 `json:"max_output_tokens,omitempty"`
	Stream          bool                `json:"stream,omitempty"`
	Reasoning       *responsesReasoning `json:"reasoning,omitempty"`
	// PromptCacheKey is a routing hint, not a cache control: the Responses API
	// caches long prefixes automatically, and this keeps a conversation's
	// requests landing on the same cache so the hit rate holds up. There is no
	// per-block breakpoint to set, so ContentBlock.Cacheable is advisory here —
	// what matters is that the prefix stays byte-identical.
	PromptCacheKey string `json:"prompt_cache_key,omitempty"`
}

type openAIInput struct {
	Type      string `json:"type,omitempty"`
	Role      string `json:"role,omitempty"`
	Content   any    `json:"content,omitempty"` // a string, or []openAIInputContent with pictures
	Output    string `json:"output,omitempty"`
	CallID    string `json:"call_id,omitempty"`
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
}

type openAIInputContent struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	ImageURL string `json:"image_url,omitempty"`
}

type openAITool struct {
	Type        string         `json:"type"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// NewOpenAIClientWithKey builds a client on a user's own key.
func NewOpenAIClientWithKey(apiKey string) (llm.LLM, error) {
	if apiKey == "" {
		return nil, errs.New(errs.CodeInternalError, "no openai api key found")
	}

	return newResponsesClient("openai", httpclient.NewHttpTransport("https://api.openai.com"), apiKey), nil
}

// newResponsesClient shares the Responses API adapter across compatible providers.
func newResponsesClient(provider string, engine transport.Transport, apiKey string) *openAIClient {
	return &openAIClient{httpClient: newProviderClient(provider, engine, jsonHeaders(apiKey))}
}

func jsonHeaders(apiKey string) map[string][]string {
	headers := map[string][]string{"content-type": {"application/json"}}
	if apiKey != "" {
		headers["Authorization"] = []string{"Bearer " + apiKey}
	}
	return headers
}

// Apply this after resolution, including when the owner selected a default
// model. GPT-5 and o-series reasoning models reject sampling controls.
// On newer GPT-5 versions only pass them with explicit non-reasoning mode.
func responsesTemperature(model, effort string, temperature float32) float32 {
	model = strings.TrimPrefix(model, "openai/")
	if strings.HasPrefix(model, "gpt-5") {
		if strings.HasPrefix(model, "gpt-5.") && effort == "none" {
			return temperature
		}
		return 0 // omitempty
	}
	for _, family := range []string{"o1", "o3", "o4"} {
		if model == family || strings.HasPrefix(model, family+"-") {
			return 0
		}
	}
	return temperature
}

func (c *openAIClient) toOpenAIReq(req sharedModel.ChatRequest) openAIReq {
	request := openAIReq{
		Model:           req.Model,
		Input:           toOpenAIInput(req.Messages),
		Tools:           toOpenAITools(req.Tools),
		ToolChoice:      toOpenAIToolChoice(req.ToolChoice),
		Temperature:     responsesTemperature(req.Model, req.ReasoningEffort, req.Temperature),
		MaxOutputTokens: req.MaxTokens,
		Stream:          req.Stream,
		PromptCacheKey:  req.Metadata["conversationId"],
	}
	if strings.HasPrefix(req.Model, "gpt-5") {
		request.Reasoning = &responsesReasoning{Summary: "auto"}
	} else if req.Provider == "lumo" || strings.HasPrefix(req.Model, "lumo") {
		request.Reasoning = &responsesReasoning{Effort: "high"}
	}
	if req.ReasoningEffort != "" {
		if request.Reasoning == nil {
			request.Reasoning = &responsesReasoning{}
		}
		request.Reasoning.Effort = req.ReasoningEffort
	}
	return request
}

func toOpenAIInput(messages []sharedModel.AgentMessage) []openAIInput {
	out := make([]openAIInput, 0, len(messages))

	for _, msg := range messages {
		if msg.ToolResult != nil {
			out = append(out, openAIInput{
				Type:   "function_call_output",
				CallID: msg.ToolResult.ToolCallId,
				Output: llm.JoinText(msg.ToolResult.Content, "\n\n"),
			})
			continue
		}

		if len(msg.Content) > 0 || len(msg.ToolCalls) == 0 {
			out = append(out, openAIInput{Role: string(msg.Role), Content: toOpenAIContent(msg)})
		}

		for _, call := range msg.ToolCalls {
			out = append(out, openAIInput{
				Type:      "function_call",
				CallID:    call.ID,
				Name:      call.Name,
				Arguments: string(call.Arguments),
			})
		}
	}

	return out
}

func toOpenAIContent(msg sharedModel.AgentMessage) any {
	text := llm.JoinText(msg.Content, "\n\n")
	if len(msg.Images) == 0 {
		return text
	}
	out := make([]openAIInputContent, 0, len(msg.Images)+1)
	for _, image := range msg.Images {
		out = append(out, openAIInputContent{Type: "input_image", ImageURL: imageURL(image)})
	}
	return append(out, openAIInputContent{Type: "input_text", Text: text})
}

func toOpenAITools(tools []sharedModel.ToolDefiniton) []openAITool {
	out := make([]openAITool, 0, len(tools))
	for _, tool := range tools {
		out = append(out, openAITool{
			Type:        "function",
			Name:        tool.Name,
			Description: tool.Description,
			Parameters:  toOpenAISchema(tool.InputSchema),
		})
	}
	return out
}

func toOpenAISchema(schema sharedModel.ToolSchema) map[string]any {
	out := map[string]any{
		"type": schema.Type,
	}

	if schema.Description != "" {
		out["description"] = schema.Description
	}

	if schema.Enum != nil {
		out["enum"] = *schema.Enum
	}

	if schema.Type == "object" {
		properties := make(map[string]any, len(schema.Properties))
		for name, property := range schema.Properties {
			properties[name] = toOpenAISchema(property)
		}
		// OpenAI requires object schemas to include properties, even when empty.
		out["properties"] = properties
		if schema.AdditionalProperties {
			out["additionalProperties"] = true
		}
	}

	if schema.Type == "array" && schema.Items != nil {
		out["items"] = toOpenAISchema(*schema.Items)
	}

	if len(schema.Required) > 0 {
		out["required"] = schema.Required
	}

	return out
}

func toOpenAIToolChoice(choices []sharedModel.ToolChoice) any {
	if len(choices) == 0 {
		return nil
	}

	choice := choices[0]
	switch choice.Type {
	case sharedModel.ToolChoiceAuto:
		return "auto"
	case sharedModel.ToolChoiceNone:
		return "none"
	case sharedModel.ToolChoiceRequired:
		return "required"
	case sharedModel.ToolChoiceSpecific:
		return map[string]any{
			"type": "function",
			"name": choice.Name,
		}
	default:
		return nil
	}
}

// openAIUsage reads the one spelling OpenAI uses, and no cost: OpenAI reports
// none.
func openAIUsage(usage *responsesUsage) sharedModel.Usage {
	if usage == nil {
		return sharedModel.Usage{}
	}
	return sharedModel.Usage{
		Available:       true,
		InputTokens:     usage.InputTokens,
		OutputTokens:    usage.OutputTokens,
		TotalTokens:     usage.TotalTokens,
		CacheReadTokens: usage.InputTokensDetails.CachedTokens,
	}
}

func (c *openAIClient) Chat(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
) (*sharedModel.ChatResponse, error) {
	log := logger.Logger(ctx)
	log.Debug("openai chat", "model", req.Model, "messages", len(req.Messages))
	res, err := transport.Post[responsesRes](ctx, c.httpClient, openAIResponsesPath, nil, c.toOpenAIReq(req))
	if err != nil {

		return nil, err
	}

	chatRes, err := fromResponsesRes("openai", res)
	if err != nil {
		return nil, err
	}
	chatRes.Reasoning = res.reasoning()
	chatRes.Usage = openAIUsage(res.Usage)
	return chatRes, nil
}

func (c *openAIClient) Stream(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
) <-chan sharedModel.StreamChunk {
	openAIReq := c.toOpenAIReq(req)
	openAIReq.Stream = true
	return streamChunks(ctx, c.httpClient, openAIResponsesPath, openAIReq, responsesReader())
}

// openAIStreamErrorMessage extracts a human-readable error message from a
// response.failed / response.error / response.incomplete stream event so the
// real provider error survives into logs and run status instead of a generic
// "llm responded with error".
func openAIStreamErrorMessage(event transport.SSEEvent) string {
	var ev struct {
		responsesFailure
		// Where an "error" event puts its error.
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(event.Data, &ev); err != nil {
		return fmt.Sprintf("%s: %s", event.Event, event.Data)
	}
	withCode := func(message, code string) string {
		return fmt.Sprintf("%s: %s (%s)", event.Event, message, code)
	}
	switch {
	case ev.Response.Error != nil && ev.Response.Error.Message != "":
		return withCode(ev.Response.Error.Message, ev.Response.Error.Code)
	case ev.Response.IncompleteDetails != nil && ev.Response.IncompleteDetails.Reason != "":
		return fmt.Sprintf("%s: %s", event.Event, ev.Response.IncompleteDetails.Reason)
	case ev.Error != nil && ev.Error.Message != "":
		return withCode(ev.Error.Message, ev.Error.Code)
	case ev.Message != "":
		return withCode(ev.Message, ev.Code)
	default:
		return fmt.Sprintf("%s: %s", event.Event, event.Data)
	}
}
