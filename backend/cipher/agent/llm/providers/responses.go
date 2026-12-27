package providers

import (
	"cmp"
	"encoding/json"
	"strings"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"
)

// The Responses API as OpenAI, Lumo and OpenRouter answer it. Requests differ
// enough to stay with each provider.

type responsesReasoning struct {
	Summary string `json:"summary,omitempty"`
	Effort  string `json:"effort,omitempty"`
}

type responsesRes struct {
	ID                string           `json:"id"`
	Model             string           `json:"model"`
	Output            []responsesItem  `json:"output"`
	Usage             *responsesUsage  `json:"usage"`
	Status            string           `json:"status"`
	IncompleteDetails *incompleteCause `json:"incomplete_details,omitempty"`
}

type responsesItem struct {
	ID        string             `json:"id"`
	Type      string             `json:"type"`
	Content   []responsesContent `json:"content,omitempty"`
	CallID    string             `json:"call_id,omitempty"`
	Name      string             `json:"name,omitempty"`
	Arguments string             `json:"arguments,omitempty"`
}

type responsesContent struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

type incompleteCause struct {
	Reason string `json:"reason"`
}

type responsesError struct {
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

// responsesUsage covers both spellings OpenRouter returns depending on which
// upstream API shape the model is served through.
type responsesUsage struct {
	InputTokens         int          `json:"input_tokens"`
	OutputTokens        int          `json:"output_tokens"`
	TotalTokens         int          `json:"total_tokens"`
	PromptTokens        int          `json:"prompt_tokens"`
	CompletionTokens    int          `json:"completion_tokens"`
	InputTokensDetails  tokenDetails `json:"input_tokens_details"`
	PromptTokensDetails tokenDetails `json:"prompt_tokens_details"`
	// Cost is what the call cost in OpenRouter credits (US dollars), when
	// OpenRouter reports it.
	Cost *float64 `json:"cost"`
}

type tokenDetails struct {
	CachedTokens int `json:"cached_tokens"`
}

type responsesStreamEvent struct {
	Type        string        `json:"type"`
	Response    responsesRes  `json:"response"`
	OutputIndex int           `json:"output_index"`
	Item        responsesItem `json:"item"`
	Delta       string        `json:"delta"`
	Arguments   string        `json:"arguments"`
}

// responsesFailure is an error event. It is read apart from the rest because
// its fields' types vary by provider, and a mismatch would lose the event.
type responsesFailure struct {
	Error    *responsesError `json:"error"`
	Response struct {
		Error             *responsesError  `json:"error"`
		IncompleteDetails *incompleteCause `json:"incomplete_details"`
	} `json:"response"`
}

func (ev responsesStreamEvent) toolCallStart() sharedModel.StreamChunk {
	return sharedModel.StreamChunk{
		Type:        sharedModel.ChunkEventToolCallStart,
		ToolCallID:  cmp.Or(ev.Item.CallID, ev.Item.ID),
		ToolName:    ev.Item.Name,
		OutputIndex: ev.OutputIndex,
	}
}

func (ev responsesStreamEvent) toolCallDelta(args string) sharedModel.StreamChunk {
	return sharedModel.StreamChunk{
		Type:          sharedModel.ChunkEventToolCallDelta,
		ToolArgsDelta: args,
		OutputIndex:   ev.OutputIndex,
	}
}

func (ev responsesStreamEvent) toolCallDone() sharedModel.StreamChunk {
	return sharedModel.StreamChunk{Type: sharedModel.ChunkEventToolCall, OutputIndex: ev.OutputIndex}
}

func fromResponsesRes(provider string, res responsesRes) (*sharedModel.ChatResponse, error) {
	if len(res.Output) == 0 {
		return nil, errs.New(errs.CodeInternalError, "%s: no output returned", provider)
	}

	content := make([]sharedModel.ContentBlock, 0)
	toolCalls := make([]sharedModel.ToolCall, 0)
	for _, output := range res.Output {
		switch output.Type {
		case "message":
			for _, text := range output.texts("output_text") {
				content = append(content, sharedModel.ContentBlock{Type: "text", Text: text})
			}
		case "function_call":
			toolCalls = append(toolCalls, sharedModel.ToolCall{
				ID:        output.CallID,
				Name:      output.Name,
				Arguments: json.RawMessage(cmp.Or(output.Arguments, "{}")),
			})
		}
	}

	return &sharedModel.ChatResponse{
		ID:    res.ID,
		Model: res.Model,
		Message: sharedModel.AgentMessage{
			Role:      sharedModel.RoleAssistant,
			Content:   content,
			ToolCalls: toolCalls,
		},
		Usage:      res.Usage.toModel(),
		StopReason: res.stopReason(),
	}, nil
}

// texts is the non-empty text of the item's content of one type.
func (i responsesItem) texts(contentType string) []string {
	var out []string
	for _, content := range i.Content {
		if content.Type == contentType && content.Text != "" {
			out = append(out, content.Text)
		}
	}
	return out
}

func (r responsesRes) reasoning() string {
	var parts []string
	for _, output := range r.Output {
		if output.Type == "reasoning" {
			parts = append(parts, output.texts("reasoning_text")...)
		}
	}
	return strings.Join(parts, "\n\n")
}

func (r responsesRes) stopReason() sharedModel.StopReason {
	for _, output := range r.Output {
		if output.Type == "function_call" {
			return sharedModel.StopReasonToolUse
		}
	}

	if r.IncompleteDetails != nil && r.IncompleteDetails.Reason == "max_output_tokens" {
		return sharedModel.StopReasonMaxTokens
	}

	switch r.Status {
	case "completed":
		return sharedModel.StopReasonEndTurn
	case "incomplete":
		return sharedModel.StopReasonMaxTokens
	default:
		return sharedModel.StopReasonError
	}
}

func (u *responsesUsage) toModel() sharedModel.Usage {
	if u == nil {
		return sharedModel.Usage{}
	}
	input := cmp.Or(u.InputTokens, u.PromptTokens)
	output := cmp.Or(u.OutputTokens, u.CompletionTokens)
	return sharedModel.Usage{
		Available:       true,
		InputTokens:     input,
		OutputTokens:    output,
		TotalTokens:     cmp.Or(u.TotalTokens, input+output),
		CacheReadTokens: cmp.Or(u.InputTokensDetails.CachedTokens, u.PromptTokensDetails.CachedTokens),
		Cost:            u.Cost,
	}
}

// OpenAI, Lumo and OpenRouter all stream Responses events.
func responsesReader() eventReader {
	hasArgs := map[int]bool{}
	startedTools := map[int]bool{}
	completedTools := map[int]bool{}
	sawTextDelta, sawMessage := false, false

	return func(event transport.SSEEvent, emit func(sharedModel.StreamChunk)) bool {
		data := strings.TrimSpace(string(event.Data))
		if data == "" {
			return false
		}
		if data == "[DONE]" {
			emit(sharedModel.StreamChunk{Type: sharedModel.ChunkEventCompleted})
			return true
		}

		var ev responsesStreamEvent
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			emit(errorChunk(err.Error()))
			return true
		}

		startTool := func() {
			startedTools[ev.OutputIndex] = true
			emit(ev.toolCallStart())
		}
		sendArgs := func(args string) {
			if args != "" {
				hasArgs[ev.OutputIndex] = true
				emit(ev.toolCallDelta(args))
			}
		}
		// finishTool sends the whole arguments if none were streamed.
		finishTool := func(args string) {
			if !hasArgs[ev.OutputIndex] {
				sendArgs(args)
			}
			if !completedTools[ev.OutputIndex] {
				completedTools[ev.OutputIndex] = true
				emit(ev.toolCallDone())
			}
		}

		event.Event = cmp.Or(event.Event, ev.Type)
		switch event.Event {
		case "response.created", "response.in_progress":
			emit(sharedModel.StreamChunk{Type: sharedModel.ChunkEventStarted})

		case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
			if ev.Delta != "" {
				emit(sharedModel.StreamChunk{Type: sharedModel.ChunkEventReasoning, Text: ev.Delta})
			}

		case "response.content_part.delta", "response.output_text.delta":
			if ev.Delta != "" {
				sawTextDelta = true
				emit(sharedModel.StreamChunk{Type: sharedModel.ChunkEventText, Text: ev.Delta})
			}

		case "response.output_item.added":
			switch ev.Item.Type {
			case "reasoning":
				emit(sharedModel.StreamChunk{Type: sharedModel.ChunkEventReasoning})
			case "function_call":
				startTool()
			}

		case "response.function_call_arguments.delta":
			sendArgs(ev.Delta)

		case "response.function_call_arguments.done":
			finishTool(ev.Arguments)

		case "response.output_item.done":
			switch ev.Item.Type {
			case "message":
				sawMessage = true
				if sawTextDelta {
					return false
				}
				for _, text := range ev.Item.texts("output_text") {
					emit(sharedModel.StreamChunk{Type: sharedModel.ChunkEventText, Text: text})
				}
			case "function_call":
				if !startedTools[ev.OutputIndex] {
					startTool()
				}
				finishTool(ev.Item.Arguments)
			}

		case "response.done", "response.completed", "response.incomplete":
			reason := ev.Response.stopReason()
			if event.Event == "response.incomplete" || ev.Response.Status == "incomplete" {
				// A length limit ends the turn, even mid tool call.
				details := ev.Response.IncompleteDetails
				if details == nil || details.Reason != "max_output_tokens" {
					emit(errorChunk(openAIStreamErrorMessage(event)))
					return true
				}
				reason = sharedModel.StopReasonMaxTokens
			}
			if !sawTextDelta && !sawMessage {
				for _, item := range ev.Response.Output {
					if item.Type == "message" {
						for _, text := range item.texts("output_text") {
							emit(sharedModel.StreamChunk{Type: sharedModel.ChunkEventText, Text: text})
						}
					}
				}
			}
			emit(sharedModel.StreamChunk{
				Type:       sharedModel.ChunkEventCompleted,
				Model:      ev.Response.Model,
				Usage:      ev.Response.Usage.toModel(),
				StopReason: reason,
			})
			return true
		case "response.failed", "response.error", "error":
			emit(errorChunk(openAIStreamErrorMessage(event)))
			return true
		}
		return false
	}
}
