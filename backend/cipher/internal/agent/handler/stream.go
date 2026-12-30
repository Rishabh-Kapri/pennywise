package handler

import (
	"cmp"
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

// eventToolCalls holds the calls still being streamed, by output index.
type eventToolCalls map[int]*eventToolCall

func (c eventToolCalls) at(index int) *eventToolCall {
	if c[index] == nil {
		c[index] = &eventToolCall{}
	}
	return c[index]
}

// complete moves the call at index into the step. It reports false for a call
// that never started or whose arguments aren't valid JSON.
func (c eventToolCalls) complete(index int, stepResult *sharedModel.StepResult) bool {
	tool := c[index]
	if tool == nil {
		return false
	}
	args := json.RawMessage(cmp.Or(tool.args.String(), "{}"))
	if !json.Valid(args) {
		return false
	}
	stepResult.ToolCalls = append(stepResult.ToolCalls, sharedModel.ToolCall{
		ID:        tool.id,
		Name:      tool.name,
		Arguments: args,
	})
	delete(c, index)
	return true
}

/* ProcessStream accumulates the stream events into a single StepResult for that LLM call
* Additionally it can call supplied callbacks for side effects, like logging, telemtry etc.
* A model that repeats itself is given up on with StopReasonRepeating; cancel ctx after, to stop it.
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
	defer func() { stepResult.Reasoning, _ = cutRepeats(reasoning.String()) }()
	var hasFunctionCall bool
	var textWatch, reasoningWatch repeatWatch
	repeating := func() sharedModel.StepResult {
		log.Warn("llm is repeating itself, stopping it", "textBytes", text.Len(), "reasoningBytes", reasoning.Len())
		stepResult.StopReason, stepResult.ToolCalls = sharedModel.StopReasonRepeating, nil
		stepResult.Text, _ = cutRepeats(text.String())
		return stepResult
	}

	activeTools := make(eventToolCalls)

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
				if textWatch.stuck(&text) {
					return repeating()
				}
			case sharedModel.ChunkEventReasoning:
				reasoning.WriteString(event.Text)
				if handlerCallback.OnReasoningDelta != nil {
					handlerCallback.OnReasoningDelta(event.Text)
				}
				if reasoningWatch.stuck(&reasoning) {
					return repeating()
				}

			case sharedModel.ChunkEventToolCallStart:
				hasFunctionCall = true
				tool := activeTools.at(event.OutputIndex)
				tool.id = cmp.Or(event.ToolCallID, tool.id)
				tool.name = cmp.Or(event.ToolName, tool.name)
				if handlerCallback.OnToolCallStart != nil {
					handlerCallback.OnToolCallStart(ctx, sharedModel.ToolCall{
						ID:   event.ToolCallID,
						Name: event.ToolName,
					})
				}

			case sharedModel.ChunkEventToolCallDelta:
				activeTools.at(event.OutputIndex).args.WriteString(event.ToolArgsDelta)

			case sharedModel.ChunkEventToolCall:
				activeTools.complete(event.OutputIndex, &stepResult)

			case sharedModel.ChunkEventCompleted:
				for outputIndex := range activeTools {
					if !activeTools.complete(outputIndex, &stepResult) {
						// The stream is over, so this call is lost. Say why, or the
						// run only reports a tool-use stop with no tool calls.
						log.Warn("dropping tool call with invalid JSON arguments",
							"outputIndex", outputIndex)
					}
				}
				stepResult.Usage = event.Usage
				stepResult.Model = event.Model
				stepResult.Text = text.String()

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
				log.Error("llm stream returned an error chunk")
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
