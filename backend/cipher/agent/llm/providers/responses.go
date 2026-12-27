package providers

import (
	"context"
	"encoding/json"
	"strings"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"
)

// OpenAI, Lumo and OpenRouter all speak the Responses API. OpenRouter
// additionally accepts data-only events, [DONE], and alternate usage fields.
func streamResponses(ctx context.Context, client *transport.Client, path string, payload any) <-chan sharedModel.StreamChunk {
	ctx, cancel := context.WithCancel(ctx)
	events := make(chan sharedModel.StreamChunk, 1)
	res, err := transport.StreamPost(ctx, client, path, map[string][]string{"Accept": {"text/event-stream"}}, payload)
	if err != nil {
		cancel()
		events <- sharedModel.StreamChunk{Type: sharedModel.ChunkEventError, Text: err.Error()}
		close(events)
		return events
	}

	go func() {
		defer close(events)
		defer cancel() // stop the HTTP reader even if the provider keeps the connection open

		toolArgs := map[int]*strings.Builder{}
		startedTools := map[int]bool{}
		completedTools := map[int]bool{}
		sawTextDelta := false
		sawMessage := false

		sendToolArgs := func(outputIndex int, delta string) bool {
			if delta == "" {
				return true
			}
			builder := toolArgs[outputIndex]
			if builder == nil {
				builder = &strings.Builder{}
				toolArgs[outputIndex] = builder
			}
			builder.WriteString(delta)
			return sendStreamChunk(ctx, events, sharedModel.StreamChunk{
				Type:          sharedModel.ChunkEventToolCallDelta,
				ToolArgsDelta: delta,
				OutputIndex:   outputIndex,
			})
		}

		sendToolDone := func(outputIndex int) bool {
			if completedTools[outputIndex] {
				return true
			}
			completedTools[outputIndex] = true
			return sendStreamChunk(ctx, events, sharedModel.StreamChunk{
				Type:        sharedModel.ChunkEventToolCall,
				OutputIndex: outputIndex,
			})
		}

		for event := range res.Events {
			data := strings.TrimSpace(string(event.Data))
			if data == "" {
				continue
			}
			if data == "[DONE]" {
				sendStreamChunk(ctx, events, sharedModel.StreamChunk{
					Type: sharedModel.ChunkEventCompleted,
				})
				return
			}

			var ev openRouterStreamEvent
			if err := json.Unmarshal([]byte(data), &ev); err != nil {
				sendStreamChunk(ctx, events, sharedModel.StreamChunk{
					Type: sharedModel.ChunkEventError,
					Text: err.Error(),
				})
				return
			}

			eventType := event.Event
			if eventType == "" {
				eventType = ev.Type
			}

			switch eventType {
			case "response.created", "response.in_progress":
				if !sendStreamChunk(ctx, events, sharedModel.StreamChunk{Type: sharedModel.ChunkEventStarted}) {
					return
				}

			case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
				if ev.Delta != "" && !sendStreamChunk(ctx, events, sharedModel.StreamChunk{
					Type: sharedModel.ChunkEventReasoning, Text: ev.Delta,
				}) {
					return
				}

			case "response.content_part.delta", "response.output_text.delta":
				if ev.Delta == "" {
					continue
				}
				sawTextDelta = true
				if !sendStreamChunk(ctx, events, sharedModel.StreamChunk{
					Type: sharedModel.ChunkEventText,
					Text: ev.Delta,
				}) {
					return
				}

			case "response.output_item.added":
				if ev.Item.Type == "reasoning" {
					if !sendStreamChunk(ctx, events, sharedModel.StreamChunk{Type: sharedModel.ChunkEventReasoning}) {
						return
					}
					continue
				}
				if ev.Item.Type != "function_call" {
					continue
				}
				startedTools[ev.OutputIndex] = true
				if !sendStreamChunk(ctx, events, sharedModel.StreamChunk{
					Type:        sharedModel.ChunkEventToolCallStart,
					ToolCallID:  openRouterCallID(ev.Item),
					ToolName:    ev.Item.Name,
					OutputIndex: ev.OutputIndex,
				}) {
					return
				}

			case "response.function_call_arguments.delta":
				if !sendToolArgs(ev.OutputIndex, ev.Delta) {
					return
				}

			case "response.function_call_arguments.done":
				if builder := toolArgs[ev.OutputIndex]; builder == nil || builder.Len() == 0 {
					if !sendToolArgs(ev.OutputIndex, ev.Arguments) {
						return
					}
				}
				if !sendToolDone(ev.OutputIndex) {
					return
				}

			case "response.output_item.done":
				switch ev.Item.Type {
				case "message":
					sawMessage = true
					if sawTextDelta {
						continue
					}
					for _, content := range ev.Item.Content {
						if content.Type == "output_text" && content.Text != "" {
							if !sendStreamChunk(ctx, events, sharedModel.StreamChunk{
								Type: sharedModel.ChunkEventText,
								Text: content.Text,
							}) {
								return
							}
						}
					}
				case "function_call":
					if !startedTools[ev.OutputIndex] {
						startedTools[ev.OutputIndex] = true
						if !sendStreamChunk(ctx, events, sharedModel.StreamChunk{
							Type:        sharedModel.ChunkEventToolCallStart,
							ToolCallID:  openRouterCallID(ev.Item),
							ToolName:    ev.Item.Name,
							OutputIndex: ev.OutputIndex,
						}) {
							return
						}
					}
					if builder := toolArgs[ev.OutputIndex]; builder == nil || builder.Len() == 0 {
						if !sendToolArgs(ev.OutputIndex, ev.Item.Arguments) {
							return
						}
					}
					if !sendToolDone(ev.OutputIndex) {
						return
					}
				}

			case "response.done", "response.completed", "response.incomplete":
				reason := toOpenRouterStopReason(ev.Response)
				if eventType == "response.incomplete" || ev.Response.Status == "incomplete" {
					// A length limit ends this turn, even mid tool call. Other
					// reasons (e.g. content filtering) are still failures.
					details := ev.Response.IncompleteDetails
					if details == nil || details.Reason != "max_output_tokens" {
						sendStreamChunk(ctx, events, sharedModel.StreamChunk{
							Type: sharedModel.ChunkEventError, Text: openAIStreamErrorMessage(eventType, event.Data),
						})
						return
					}
					reason = sharedModel.StopReasonMaxTokens
				}
				if !sawTextDelta && !sawMessage {
					for _, item := range ev.Response.Output {
						for _, block := range item.Content {
							if item.Type == "message" && block.Type == "output_text" && block.Text != "" {
								if !sendStreamChunk(ctx, events, sharedModel.StreamChunk{Type: sharedModel.ChunkEventText, Text: block.Text}) {
									return
								}
							}
						}
					}
				}
				sendStreamChunk(ctx, events, sharedModel.StreamChunk{
					Type:       sharedModel.ChunkEventCompleted,
					Model:      ev.Response.Model,
					Usage:      toOpenRouterUsage(ev.Response.Usage),
					StopReason: reason,
				})
				return

			case "response.failed", "response.error", "error":
				sendStreamChunk(ctx, events, sharedModel.StreamChunk{
					Type: sharedModel.ChunkEventError,
					Text: openAIStreamErrorMessage(eventType, event.Data),
				})
				return
			}
		}
	}()

	return events
}

func sendStreamChunk(
	ctx context.Context,
	events chan<- sharedModel.StreamChunk,
	chunk sharedModel.StreamChunk,
) bool {
	select {
	case events <- chunk:
		return true
	case <-ctx.Done():
		return false
	}
}
