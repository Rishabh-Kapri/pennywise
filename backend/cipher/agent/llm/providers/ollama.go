package providers

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/agent/llm"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/httpclient"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"
)

const ollamaChatPath = "/api/chat"

type ollamaClient struct {
	httpClient *transport.Client
}

type ollamaChatReq struct {
	Model     string          `json:"model"`
	Messages  []ollamaMessage `json:"messages"`
	Tools     []ollamaTool    `json:"tools,omitempty"`
	Stream    bool            `json:"stream"`
	Options   map[string]any  `json:"options,omitempty"`
	KeepAlive string          `json:"keep_alive,omitempty"`
	Format    any             `json:"format,omitempty"`
	// Think turns a thinking model's reasoning on or off. Nil leaves the
	// model's default (on, for models that can think).
	Think *bool `json:"think,omitempty"`
}

type ollamaMessage struct {
	Thinking  string           `json:"thinking,omitempty"`
	ToolName  string           `json:"tool_name,omitempty"`
	Role      string           `json:"role"`
	Content   string           `json:"content"`
	Images    []string         `json:"images,omitempty"`
	ToolCalls []ollamaToolCall `json:"tool_calls,omitempty"`
}

type ollamaTool struct {
	Type     string         `json:"type"`
	Function ollamaFunction `json:"function"`
}

type ollamaFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type ollamaToolCall struct {
	Function ollamaToolCallFunction `json:"function"`
}

type ollamaToolCallFunction struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type ollamaChatRes struct {
	Error           string        `json:"error,omitempty"`
	Model           string        `json:"model"`
	Message         ollamaMessage `json:"message"`
	Done            bool          `json:"done"`
	DoneReason      string        `json:"done_reason"`
	PromptEvalCount int           `json:"prompt_eval_count"`
	EvalCount       int           `json:"eval_count"`
}

// NewUserOllamaClient talks to a user's own Ollama server. httpClient must be
// one that refuses private addresses (internal/userllm), since the URL is
// user input. apiKey is optional, for servers behind an auth proxy.
func NewUserOllamaClient(baseURL, apiKey string, httpClient *http.Client) (llm.LLM, error) {
	if baseURL == "" {
		return nil, errs.New(errs.CodeInternalError, "no ollama url found")
	}
	opts := []transport.Option{transport.WithPropagateInternalHeaders(false)}
	if apiKey != "" {
		opts = append(opts, transport.WithDefaultHeaders(map[string][]string{
			"Authorization": {"Bearer " + apiKey},
		}))
	}
	return &ollamaClient{
		httpClient: transport.NewClient(
			"ollama",
			httpclient.NewHttpTransportWithClient(baseURL, httpClient),
			opts...,
		),
	}, nil
}

// defaultContextWindow is what a call gets that doesn't ask for more. Ollama's
// own default cuts long prompts off without saying so, and it reloads the
// model whenever the window changes, which can leave it stuck. So steps that
// share a model should share this.
const defaultContextWindow = 16384

func (c *ollamaClient) toOllamaReq(req sharedModel.ChatRequest) ollamaChatReq {
	options := make(map[string]any)
	if req.Temperature != 0 {
		options["temperature"] = req.Temperature
	}
	if req.MaxTokens != 0 {
		options["num_predict"] = req.MaxTokens
	}
	options["num_ctx"] = cmp.Or(req.ContextWindow, defaultContextWindow)

	format := req.Format
	if s, ok := format.(string); ok && s != "json" {
		format = nil
	}

	// A thinking model spends num_predict on its reasoning before the answer,
	// so a structured reply (extraction, classification) comes back empty and
	// cut off. Those steps don't need reasoning: turn it off for them, and
	// when the caller asks for low effort. A model that can't think ignores it.
	var think *bool
	if format != nil || req.ReasoningEffort == "low" {
		off := false
		think = &off
	}

	return ollamaChatReq{
		Think:     think,
		Model:     req.Model,
		Messages:  toOllamaMessages(req.Messages),
		Tools:     toOllamaTools(req.Tools),
		Stream:    false,
		Options:   options,
		KeepAlive: "1h",
		Format:    format,
	}
}

func toOllamaMessages(messages []sharedModel.AgentMessage) []ollamaMessage {
	out := make([]ollamaMessage, 0, len(messages))

	for _, msg := range messages {
		if msg.ToolResult != nil {
			out = append(out, ollamaMessage{
				Role:     string(sharedModel.RoleTool),
				ToolName: msg.ToolResult.Name,
				Content:  contentBlocksText(msg.ToolResult.Content),
			})
			continue
		}

		ollamaMsg := ollamaMessage{
			Role:    string(msg.Role),
			Content: contentBlocksText(msg.Content),
			Images:  msg.Images,
		}
		for _, call := range msg.ToolCalls {
			ollamaMsg.ToolCalls = append(ollamaMsg.ToolCalls, toOllamaToolCall(call))
		}

		out = append(out, ollamaMsg)
	}

	return out
}

func toOllamaToolCall(call sharedModel.ToolCall) ollamaToolCall {
	return ollamaToolCall{
		Function: ollamaToolCallFunction{
			Name:      call.Name,
			Arguments: call.Arguments,
		},
	}
}

func toOllamaTools(tools []sharedModel.ToolDefiniton) []ollamaTool {
	out := make([]ollamaTool, 0, len(tools))
	for _, tool := range tools {
		out = append(out, ollamaTool{
			Type: "function",
			Function: ollamaFunction{
				Name:        tool.Name,
				Description: tool.Description,
				Parameters:  toOpenAISchema(tool.InputSchema),
			},
		})
	}
	return out
}

func (c *ollamaClient) fromOllamaRes(res ollamaChatRes) sharedModel.ChatResponse {
	toolCalls := make([]sharedModel.ToolCall, 0, len(res.Message.ToolCalls))
	for i, call := range res.Message.ToolCalls {
		toolCalls = append(toolCalls, sharedModel.ToolCall{
			ID:        fmt.Sprintf("ollama_tool_%d", i),
			Name:      call.Function.Name,
			Arguments: call.Function.Arguments,
		})
	}

	content := make([]sharedModel.ContentBlock, 0)
	if res.Message.Content != "" {
		content = append(content, sharedModel.ContentBlock{Type: "text", Text: res.Message.Content})
	}

	return sharedModel.ChatResponse{
		Model: res.Model,
		Message: sharedModel.AgentMessage{
			Role:      sharedModel.RoleAssistant,
			Content:   content,
			ToolCalls: toolCalls,
		},
		Usage: sharedModel.Usage{
			InputTokens:  res.PromptEvalCount,
			OutputTokens: res.EvalCount,
			TotalTokens:  res.PromptEvalCount + res.EvalCount,
		},
		StopReason:  toOllamaStopReason(res),
		RawProvider: res,
	}
}

func toOllamaStopReason(res ollamaChatRes) sharedModel.StopReason {
	if len(res.Message.ToolCalls) > 0 && res.DoneReason != "length" {
		return sharedModel.StopReasonToolUse
	}

	switch res.DoneReason {
	case "", "stop", "unload":
		if res.Done {
			return sharedModel.StopReasonEndTurn
		}
	case "length":
		return sharedModel.StopReasonMaxTokens
	}

	return sharedModel.StopReasonError
}

func (c *ollamaClient) Chat(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
) (*sharedModel.ChatResponse, error) {
	log := logger.Logger(ctx)

	// reqJson, err := json.Marshal(c.toOllamaReq(req))
	// log.Debug("ollama", "req", string(reqJson))

	res, err := transport.Post[ollamaChatRes](ctx, c.httpClient, ollamaChatPath, nil, c.toOllamaReq(req))
	if err != nil {
		log.Error("error while sending /api/chat", "error", err)
		return nil, err
	}

	chatRes := c.fromOllamaRes(res)
	// log.Info("/api/chat", "res", chatRes)
	return &chatRes, nil
}

func (c *ollamaClient) Stream(
	ctx context.Context,
	req sharedModel.ChatRequest,
	conversationID *string,
) <-chan sharedModel.StreamChunk {
	payload := c.toOllamaReq(req)
	payload.Stream = true
	events := make(chan sharedModel.StreamChunk)
	go func() {
		defer close(events)
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		send := func(chunk sharedModel.StreamChunk) bool {
			return sendStreamChunk(ctx, events, chunk)
		}
		headers := map[string][]string{"Accept": {"application/x-ndjson"}}
		res, err := transport.StreamPost(ctx, c.httpClient, ollamaChatPath, headers, payload)
		if err != nil {
			send(sharedModel.StreamChunk{Type: sharedModel.ChunkEventError, Text: err.Error()})
			return
		}

		toolIndex := 0
		for event := range res.Events {
			var part ollamaChatRes
			if err := json.Unmarshal(event.Data, &part); err != nil || part.Error != "" {
				send(sharedModel.StreamChunk{Type: sharedModel.ChunkEventError, Text: cmp.Or(part.Error, "invalid Ollama response")})
				return
			}
			if text := part.Message.Thinking; text != "" && !send(sharedModel.StreamChunk{Type: sharedModel.ChunkEventReasoning, Text: text}) {
				return
			}
			if text := part.Message.Content; text != "" && !send(sharedModel.StreamChunk{Type: sharedModel.ChunkEventText, Text: text}) {
				return
			}
			// Ollama sends complete calls without IDs, sometimes before the
			// final usage-only chunk. Give each call its own replayable ID.
			for _, call := range part.Message.ToolCalls {
				if !send(sharedModel.StreamChunk{
					Type: sharedModel.ChunkEventToolCallStart, OutputIndex: toolIndex,
					ToolCallID: uuid.NewString(), ToolName: call.Function.Name,
				}) || !send(sharedModel.StreamChunk{
					Type: sharedModel.ChunkEventToolCallDelta, OutputIndex: toolIndex,
					ToolArgsDelta: string(call.Function.Arguments),
				}) || !send(sharedModel.StreamChunk{Type: sharedModel.ChunkEventToolCall, OutputIndex: toolIndex}) {
					return
				}
				toolIndex++
			}
			if part.Done {
				reason := toOllamaStopReason(part)
				if reason == sharedModel.StopReasonEndTurn && toolIndex > 0 {
					reason = sharedModel.StopReasonToolUse
				}
				send(sharedModel.StreamChunk{
					Type: sharedModel.ChunkEventCompleted, Model: part.Model,
					StopReason: reason, Usage: c.fromOllamaRes(part).Usage,
				})
				return
			}
		}
		send(sharedModel.StreamChunk{Type: sharedModel.ChunkEventError, Text: "Ollama stream ended before completion"})
	}()
	return events
}
