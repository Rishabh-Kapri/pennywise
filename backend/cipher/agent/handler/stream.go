package handler

import (
	"context"
	"encoding/json"
	"strings"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type StreamHandler struct {
	OnTextDelta      func(textDelta string)
	OnReasoningDelta func(textDelta string)
	OnToolCallStart  func(ctx context.Context, tool sharedModel.ToolCall)
}

type eventToolCall struct {
	id   string
	name string
	args strings.Builder
}

func appendCompletedToolCall(
	stepResult *sharedModel.StepResult,
	activeTool *eventToolCall,
) bool {
	if activeTool == nil {
		return false
	}

	toolArgs := activeTool.args.String()
	if toolArgs == "" {
		toolArgs = "{}"
	}
	if !json.Valid([]byte(toolArgs)) {
		return false
	}

	tool := sharedModel.ToolCall{
		ID:        activeTool.id,
		Name:      activeTool.name,
		Arguments: json.RawMessage(toolArgs),
	}
	stepResult.ToolCalls = append(stepResult.ToolCalls, tool)
	return true
}

/* ProcessStream accumulates the stream events into a single StepResult for that LLM call
* Additionally it can call supplied callbacks for side effects, like logging, telemtry etc.
 */
func ProcessStream(
	ctx context.Context,
	req *sharedModel.ChatRequest,
	events <-chan sharedModel.StreamChunk,
	handlerCallback StreamHandler,
) (stepResult sharedModel.StepResult) {
	log := logger.Logger(ctx)
	stepResult = sharedModel.StepResult{MaxTokens: req.MaxTokens}
	var text strings.Builder
	var reasoning strings.Builder
	defer func() { stepResult.Reasoning = reasoning.String() }()
	var hasFunctionCall bool

	activeTools := make(map[int]*eventToolCall)

	// this blocks until the stream is closed or the context is cancelled
	// used to accumulate the stream events into a single StepResult
	for {
		select {
		case event, ok := <-events:
			if !ok {
				if stepResult.StopReason == "" {
					log.Error("llm stream closed without a completion or error event")
					stepResult.StopReason = sharedModel.StopReasonError
					stepResult.Err = errs.New(errs.CodeInternalError, "llm stream closed without a completion event")
				} else {
					log.Info("channel closed")
				}
				return stepResult
			}
			switch event.Type {
			case sharedModel.ChunkEventText:
				text.WriteString(event.Text)
				if handlerCallback.OnTextDelta != nil {
					handlerCallback.OnTextDelta(event.Text)
				}
			case sharedModel.ChunkEventReasoning:
				reasoning.WriteString(event.Text)
				if handlerCallback.OnReasoningDelta != nil {
					handlerCallback.OnReasoningDelta(event.Text)
				}

			case sharedModel.ChunkEventToolCallStart:
				hasFunctionCall = true
				// create new eventTool
				eventTool := activeTools[event.OutputIndex]
				if eventTool == nil {
					eventTool = &eventToolCall{}
					activeTools[event.OutputIndex] = eventTool
				}
				if event.ToolCallID != "" {
					eventTool.id = event.ToolCallID
				}
				if event.ToolName != "" {
					eventTool.name = event.ToolName
				}
				if handlerCallback.OnToolCallStart != nil {
					handlerCallback.OnToolCallStart(ctx, sharedModel.ToolCall{
						ID:   event.ToolCallID,
						Name: event.ToolName,
					})
				}

			case sharedModel.ChunkEventToolCallDelta:
				activeTool := activeTools[event.OutputIndex]
				if activeTool == nil {
					activeTool = &eventToolCall{}
					activeTools[event.OutputIndex] = activeTool
				}
				activeTool.args.WriteString(event.ToolArgsDelta)

			case sharedModel.ChunkEventToolCall:
				// tool call stream is done
				activeTool := activeTools[event.OutputIndex]
				if appendCompletedToolCall(&stepResult, activeTool) {
					activeTool.args.Reset()
					delete(activeTools, event.OutputIndex)
				}

			case sharedModel.ChunkEventCompleted:
				for outputIndex, activeTool := range activeTools {
					if appendCompletedToolCall(&stepResult, activeTool) {
						activeTool.args.Reset()
						delete(activeTools, outputIndex)
					} else if activeTool != nil {
						// The stream is over, so this call is lost. Say why, or the
						// run only reports a tool-use stop with no tool calls.
						log.Warn("dropping tool call with invalid JSON arguments",
							"tool", activeTool.name, "id", activeTool.id)
					}
				}
				stepResult.Usage = event.Usage
				stepResult.Model = event.Model
				stepResult.Text = text.String()

				text.Reset()

				if event.StopReason == sharedModel.StopReasonMaxTokens {
					// Never execute a call from a truncated response.
					stepResult.ToolCalls = nil
					stepResult.StopReason = event.StopReason
				} else if hasFunctionCall || len(stepResult.ToolCalls) > 0 {
					stepResult.StopReason = sharedModel.StopReasonToolUse
				} else if event.StopReason != "" {
					stepResult.StopReason = event.StopReason
				} else {
					stepResult.StopReason = sharedModel.StopReasonEndTurn
				}
				// Wait for the stream to close before returning: its usage row
				// is written when it closes, and the run's totals are rolled up
				// right after this returns.
				drainStream(ctx, events)
				return stepResult

			case sharedModel.ChunkEventError:
				log.Error("llm stream returned an error chunk", "error", event.Text)
				stepResult.StopReason = sharedModel.StopReasonError
				if event.Text != "" {
					stepResult.Err = errs.New(errs.CodeInternalError, "llm stream error: %s", event.Text)
				}
				return stepResult
			}
		case <-ctx.Done():
			stepResult.Err = ctx.Err()
			stepResult.StopReason = sharedModel.StopReasonError
			return stepResult
		}
	}
}

// drainStream reads events until the producer closes the channel or ctx ends.
func drainStream(ctx context.Context, events <-chan sharedModel.StreamChunk) {
	for {
		select {
		case _, ok := <-events:
			if !ok {
				return
			}
		case <-ctx.Done():
			return
		}
	}
}
