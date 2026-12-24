package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/agent/llm"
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
	Model           string        `json:"model"`
	Input           []openAIInput `json:"input"`
	Tools           []openAITool  `json:"tools,omitempty"`
	ToolChoice      any           `json:"tool_choice,omitempty"`
	Temperature     float32       `json:"temperature,omitempty"`
	MaxOutputTokens int           `json:"max_output_tokens,omitempty"`
	Stream          bool          `json:"stream,omitempty"`
	Reasoning       *struct {
		Summary string `json:"summary,omitempty"`
		Effort  string `json:"effort,omitempty"`
	} `json:"reasoning,omitempty"`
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

type openAIRes struct {
	ID                string                   `json:"id"`
	Model             string                   `json:"model"`
	Output            []openAIOutput           `json:"output"`
	Usage             *openAIUsage             `json:"usage"`
	Status            string                   `json:"status"`
	IncompleteDetails *openAIIncompleteDetails `json:"incomplete_details,omitempty"`
}

type openAIOutput struct {
	ID        string                `json:"id"`
	Type      string                `json:"type"`
	Role      string                `json:"role"`
	Content   []openAIOutputContent `json:"content"`
	CallID    string                `json:"call_id"`
	Name      string                `json:"name"`
	Arguments string                `json:"arguments"`
}

type openAIOutputContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type openAIIncompleteDetails struct {
	Reason string `json:"reason"`
}

type openAIUsage struct {
	InputTokens        int                     `json:"input_tokens"`
	OutputTokens       int                     `json:"output_tokens"`
	TotalTokens        int                     `json:"total_tokens"`
	InputTokensDetails openAIInputTokenDetails `json:"input_tokens_details"`
}

type openAIInputTokenDetails struct {
	CachedTokens int `json:"cached_tokens"`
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
	headers := map[string][]string{"content-type": {"application/json"}}
	if apiKey != "" {
		headers["Authorization"] = []string{fmt.Sprintf("Bearer %s", apiKey)}
	}
	return &openAIClient{
		httpClient: transport.NewClient(
			provider,
			engine,
			transport.WithDefaultHeaders(headers),
			transport.WithPropagateInternalHeaders(false),
		),
	}
}

func (c *openAIClient) toOpenAIReq(req sharedModel.ChatRequest) openAIReq {
	request := openAIReq{
		Model:           req.Model,
		Input:           toOpenAIInput(req.Messages),
		Tools:           toOpenAITools(req.Tools),
		ToolChoice:      toOpenAIToolChoice(req.ToolChoice),
		Temperature:     req.Temperature,
		MaxOutputTokens: req.MaxTokens,
		Stream:          req.Stream,
		PromptCacheKey:  req.Metadata["conversationId"],
	}
	if strings.HasPrefix(req.Model, "gpt-5") {
		request.Reasoning = &struct {
			Summary string `json:"summary,omitempty"`
			Effort  string `json:"effort,omitempty"`
		}{Summary: "auto"}
	} else if req.Provider == "lumo" || strings.HasPrefix(req.Model, "lumo") {
		request.Reasoning = &struct {
			Summary string `json:"summary,omitempty"`
			Effort  string `json:"effort,omitempty"`
		}{Effort: "high"}
	}
	if req.ReasoningEffort != "" {
		if request.Reasoning == nil {
			request.Reasoning = &struct {
				Summary string `json:"summary,omitempty"`
				Effort  string `json:"effort,omitempty"`
			}{}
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
				Output: contentBlocksText(msg.ToolResult.Content),
			})
			continue
		}

		if len(msg.Content) > 0 || len(msg.ToolCalls) == 0 {
			out = append(out, openAIInput{Role: string(msg.Role), Content: toOpenAIContent(msg)})
		}

		for _, call := range msg.ToolCalls {
			out = append(out, toOpenAIFunctionCall(call))
		}
	}

	return out
}

func toOpenAIFunctionCall(call sharedModel.ToolCall) openAIInput {
	return openAIInput{
		Type:      "function_call",
		CallID:    call.ID,
		Name:      call.Name,
		Arguments: string(call.Arguments),
	}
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

func (c *openAIClient) fromOpenAIRes(res openAIRes) (sharedModel.ChatResponse, error) {
	if len(res.Output) == 0 {
		return sharedModel.ChatResponse{}, errs.New(errs.CodeInternalError, "openai: no output returned")
	}

	content := make([]sharedModel.ContentBlock, 0)
	toolCalls := make([]sharedModel.ToolCall, 0)
	var reasoning strings.Builder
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
				ID:        output.CallID,
				Name:      output.Name,
				Arguments: json.RawMessage(output.Arguments),
			})
		case "reasoning":
			for _, item := range output.Content {
				if item.Type == "reasoning_text" && item.Text != "" {
					if reasoning.Len() > 0 {
						reasoning.WriteString("\n\n")
					}
					reasoning.WriteString(item.Text)
				}
			}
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
		Reasoning:   reasoning.String(),
		Usage:       toOpenAIUsage(res.Usage),
		StopReason:  toOpenAIStopReason(res),
		RawProvider: res,
	}, nil
}

func toOpenAIUsage(usage *openAIUsage) sharedModel.Usage {
	if usage == nil {
		return sharedModel.Usage{}
	}
	return sharedModel.Usage{
		Available: true, InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens,
		TotalTokens: usage.TotalTokens, CacheReadTokens: usage.InputTokensDetails.CachedTokens,
	}
}

func toOpenAIStopReason(res openAIRes) sharedModel.StopReason {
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

func toOpenAIContent(msg sharedModel.AgentMessage) any {
	text := contentBlocksText(msg.Content)
	if len(msg.Images) == 0 {
		return text
	}
	out := make([]openAIInputContent, 0, len(msg.Images)+1)
	for _, image := range msg.Images {
		out = append(out, openAIInputContent{Type: "input_image", ImageURL: imageURL(image)})
	}
	return append(out, openAIInputContent{Type: "input_text", Text: text})
}

func contentBlocksText(blocks []sharedModel.ContentBlock) string {
	parts := make([]string, 0, len(blocks))
	for _, block := range blocks {
		if block.Type == "text" && block.Text != "" {
			parts = append(parts, block.Text)
		}
	}
	return strings.Join(parts, "\n\n")
}

func (c *openAIClient) Chat(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
) (*sharedModel.ChatResponse, error) {
	log := logger.Logger(ctx)
	openAIReq := c.toOpenAIReq(req)
	log.Debug("openai chat", "model", req.Model, "messages", len(req.Messages))
	res, err := transport.Post[openAIRes](ctx, c.httpClient, openAIResponsesPath, nil, openAIReq)
	if err != nil {
		log.Error("error while sending /v1/responses", "error", err)
		return nil, err
	}

	chatRes, err := c.fromOpenAIRes(res)
	if err != nil {
		return nil, err
	}

	return &chatRes, nil
}

func (c *openAIClient) Stream(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
) <-chan sharedModel.StreamChunk {
	log := logger.Logger(ctx)
	openAIReq := c.toOpenAIReq(req)
	openAIReq.Stream = true
	log.Info("sending stream req")
	events := make(chan sharedModel.StreamChunk, 1)

	headers := map[string][]string{
		"Accept": {"text/event-stream"},
	}
	res, err := transport.StreamPost(ctx, c.httpClient, openAIResponsesPath, headers, openAIReq)
	if err != nil {
		log.Error("error while sending streaming /v1/responses", "error", err)
		events <- sharedModel.StreamChunk{Type: sharedModel.ChunkEventError, Text: err.Error()}
		close(events)
		return events
	}

	log.Info("stream req done", "status", res.StatusCode)

	go func() {
		defer func() {
			close(events)
		}()

		for event := range res.Events {
			// parsed, _ := utils.UnmarshalResponse[any](event.Data)
			// log.Info("event loop", "event", event.Event, "data", parsed)
			// log.Info("event loop", "event", event.Event)

			switch event.Event {
			case "response.created":
				events <- sharedModel.StreamChunk{
					Type: sharedModel.ChunkEventStarted,
				}
			case "response.output_item.added":
				var ev struct {
					OutputIndex int `json:"output_index"`
					Item        struct {
						CallID string `json:"call_id"`
						ID     string `json:"id"`
						Type   string `json:"type"` // function_call, message
						Name   string `json:"name"` // function name
						Role   string `json:"role"` // assistant
					} `json:"item"`
				}
				if err := json.Unmarshal(event.Data, &ev); err != nil {
					log.Error(
						"failed to unmarshal stream event",
						"event",
						event.Event,
						"data",
						string(event.Data),
						"error",
						err,
					)
					continue
				}
				switch ev.Item.Type {
				case "message":
					// simple message call, skip
				case "reasoning":
					// The item marks the reasoning phase; a summary may arrive later.
					events <- sharedModel.StreamChunk{Type: sharedModel.ChunkEventReasoning}
				case "function_call":
					if ev.Item.CallID == "" {
						ev.Item.CallID = ev.Item.ID
					}
					// function call started, send a tool call event
					events <- sharedModel.StreamChunk{
						Type:        sharedModel.ChunkEventToolCallStart,
						ToolCallID:  ev.Item.CallID,
						ToolName:    ev.Item.Name,
						OutputIndex: ev.OutputIndex,
					}
				}
			case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
				var ev struct {
					Delta string `json:"delta"`
				}
				if err := json.Unmarshal(event.Data, &ev); err != nil {
					log.Error("failed to unmarshal reasoning delta", "error", err)
					continue
				}
				if ev.Delta != "" {
					events <- sharedModel.StreamChunk{Type: sharedModel.ChunkEventReasoning, Text: ev.Delta}
				}
			case "response.output_text.delta":
				var ev struct {
					Delta string `json:"delta"`
				}
				if err := json.Unmarshal(event.Data, &ev); err != nil {
					log.Error(
						"failed to unmarshal stream event",
						"event",
						event.Event,
						"data",
						string(event.Data),
						"error",
						err,
					)
					continue
				}
				events <- sharedModel.StreamChunk{
					Type: sharedModel.ChunkEventText,
					Text: ev.Delta,
				}
			case "response.function_call_arguments.delta":
				var ev struct {
					OutputIndex int    `json:"output_index"`
					Delta       string `json:"delta"`
				}
				if err := json.Unmarshal(event.Data, &ev); err != nil {
					log.Error(
						"failed to unmarshal stream event",
						"event",
						event.Event,
						"data",
						string(event.Data),
						"error",
						err,
					)
					continue
				}
				events <- sharedModel.StreamChunk{
					Type:          sharedModel.ChunkEventToolCallDelta,
					ToolArgsDelta: ev.Delta,
					OutputIndex:   ev.OutputIndex,
				}
			case "response.function_call_arguments.done":
				var ev struct {
					OutputIndex int `json:"output_index"`
				}
				if err := json.Unmarshal(event.Data, &ev); err != nil {
					log.Error(
						"failed to unmarshal stream event",
						"event",
						event.Event,
						"data",
						string(event.Data),
						"error",
						err,
					)
					continue
				}
				events <- sharedModel.StreamChunk{
					Type:        sharedModel.ChunkEventToolCall, // this event should merge all the tool related chunks
					OutputIndex: ev.OutputIndex,
				}
			// @TODO: handle incomplete here too
			case "response.completed":
				var ev struct {
					Response struct {
						ID                string `json:"id"`
						Model             string `json:"model"`
						Status            string `json:"status"`
						IncompleteDetails *struct {
							Reason string `json:"reason"`
						} `json:"incomplete_details"`
						Usage *struct {
							InputTokens         int `json:"input_tokens"`
							OutputTokens        int `json:"output_tokens"`
							OutputTokensDetails *struct {
								ReasoningTokens int `json:"reasoning_tokens"`
							} `json:"output_tokens_details"`
							InputTokensDetails *struct {
								CachedTokens int `json:"cached_tokens"`
							} `json:"input_tokens_details"`
						} `json:"usage"`
					} `json:"response"`
				}

				if err := json.Unmarshal(event.Data, &ev); err != nil {
					log.Error(
						"failed to unmarshal stream event",
						"event",
						event.Event,
						"data",
						string(event.Data),
						"error",
						err,
					)
					continue
				}
				response := openAIRes{
					Status: ev.Response.Status,
					IncompleteDetails: func() *openAIIncompleteDetails {
						if ev.Response.IncompleteDetails == nil {
							return nil
						}
						return &openAIIncompleteDetails{Reason: ev.Response.IncompleteDetails.Reason}
					}(),
				}
				usage := sharedModel.Usage{}
				if ev.Response.Usage != nil {
					usage.Available = true
					usage.InputTokens = ev.Response.Usage.InputTokens
					usage.OutputTokens = ev.Response.Usage.OutputTokens
					usage.TotalTokens = usage.InputTokens + usage.OutputTokens
					if ev.Response.Usage.InputTokensDetails != nil {
						usage.CacheReadTokens = ev.Response.Usage.InputTokensDetails.CachedTokens
					}
				}
				events <- sharedModel.StreamChunk{
					Type:       sharedModel.ChunkEventCompleted,
					Usage:      usage,
					StopReason: toOpenAIStopReason(response),
					Model:      ev.Response.Model,
				}
			case "response.failed", "response.error", "response.incomplete", "error":
				errMsg := openAIStreamErrorMessage(event.Event, event.Data)
				log.Error("openai stream returned an error event", "event", event.Event, "data", string(event.Data))
				events <- sharedModel.StreamChunk{
					Type: sharedModel.ChunkEventError,
					Text: errMsg,
				}
			}
		}
	}()

	return events
}

// openAIStreamErrorMessage extracts a human-readable error message from a
// response.failed / response.error / response.incomplete stream event so the
// real provider error survives into logs and run status instead of a generic
// "llm responded with error".
func openAIStreamErrorMessage(eventName string, data []byte) string {
	var ev struct {
		// top-level shape used by "error" events
		Code    string `json:"code"`
		Message string `json:"message"`
		Error   *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		Response *struct {
			Status string `json:"status"`
			Error  *struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
			IncompleteDetails *struct {
				Reason string `json:"reason"`
			} `json:"incomplete_details"`
		} `json:"response"`
	}
	if err := json.Unmarshal(data, &ev); err == nil {
		if ev.Response != nil {
			if ev.Response.Error != nil && ev.Response.Error.Message != "" {
				return fmt.Sprintf("%s: %s (%s)", eventName, ev.Response.Error.Message, ev.Response.Error.Code)
			}
			if ev.Response.IncompleteDetails != nil && ev.Response.IncompleteDetails.Reason != "" {
				return fmt.Sprintf("%s: %s", eventName, ev.Response.IncompleteDetails.Reason)
			}
		}
		if ev.Error != nil && ev.Error.Message != "" {
			return fmt.Sprintf("%s: %s (%s)", eventName, ev.Error.Message, ev.Error.Code)
		}
		if ev.Message != "" {
			return fmt.Sprintf("%s: %s (%s)", eventName, ev.Message, ev.Code)
		}
	}
	return fmt.Sprintf("%s: %s", eventName, string(data))
}
