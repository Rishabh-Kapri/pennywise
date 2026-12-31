package agent

import (
	"context"
	"errors"
	"sync"
	"time"
	"unicode/utf8"

	"go.opentelemetry.io/otel/attribute"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/tools"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/otelSDK"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
)

// toolErrorContentLimit bounds how much of a failed tool's error text is handed
// back to the model. Raw driver errors can be very large and would otherwise eat
// the context window.
const toolErrorContentLimit = 2_000

// toolRunner executes the tool calls of a turn.
type toolRunner struct {
	tools     *tools.ToolRegistry
	telemetry *otelSDK.Telemetry
}

// toolExecution is one finished tool call. tool is nil when there is none by
// that name.
type toolExecution struct {
	tool     tools.Tool
	result   sharedModel.ToolResult
	duration time.Duration
}

// runAll runs the calls of one turn concurrently and returns their executions
// in the order of calls. A call that failed has an error result.
func (t toolRunner) runAll(
	ctx context.Context,
	session *privacy.Session,
	calls []sharedModel.ToolCall,
) []toolExecution {
	log := logger.Logger(ctx)
	executions := make([]toolExecution, len(calls))
	var wg sync.WaitGroup
	for i, call := range calls {
		wg.Go(func() {
			started := time.Now()
			tool, result, err := t.execute(ctx, session, call)
			if err != nil {
				// Hand the failure back to the model instead of dropping it, so it
				// can correct a bad query rather than losing the whole run.
				log.Error("tool execution failed", "tool", call.Name, "status", errs.StatusOf(err))
				failed := toolError(call, truncateText(toolErrorText(err), toolErrorContentLimit))
				result = &failed
			}
			executions[i] = toolExecution{tool: tool, result: *result, duration: time.Since(started)}
		})
	}
	wg.Wait()
	return executions
}

// execute runs one tool call. The tool is nil when the model asked for one
// that doesn't exist; with an error and a tool, the caller can still show its
// failure.
func (t toolRunner) execute(
	ctx context.Context,
	session *privacy.Session,
	toolCall sharedModel.ToolCall,
) (tools.Tool, *sharedModel.ToolResult, error) {
	ctx, span := t.telemetry.TraceStartWithScope(ctx, otelSDK.AgentScope, "execute_tool "+toolCall.Name)
	defer span.End()

	tool, err := t.tools.GetTool(toolCall.Name)
	if err != nil {
		setSpanError(span, err)
		return nil, nil, errs.Wrap(errs.CodeToolNotFound, "tool not found", err)
	}
	recordToolRequest(span, session, toolCall, tool)

	started := time.Now()
	toolResult, err := tool.Execute(ctx, toolCall)
	span.SetAttributes(attribute.Float64("tool.execution.duration_ms", float64(time.Since(started))/float64(time.Millisecond)))
	if err != nil {
		setSpanError(span, err)
		return tool, nil, errs.Wrap(errs.CodeToolExecuteFail, "tool execution failed", err)
	}

	recordToolResult(span, session, toolCall, toolResult)
	return tool, toolResult, nil
}

// toolErrorText is what the model hears of a failure: what it can put right, or
// that it can't. Our own errors would only confuse it.
func toolErrorText(err error) string {
	if mistake, ok := errors.AsType[*tools.InputError](err); ok {
		return mistake.Message + " Correct this and call the tool again."
	}
	for cause := err; cause != nil; cause = errors.Unwrap(cause) {
		if e, ok := cause.(*errs.Error); ok && (e.Code == errs.CodeInvalidArgument || e.Code == errs.CodeToolNotFound && e.Err == nil) {
			text := e.Message
			if e.Err != nil {
				text += ": " + e.Err.Error()
			}
			return text + ". Correct this and try again."
		}
	}
	return "This couldn't be looked up because of a problem in Pennywise, not in the call. Don't guess the answer."
}

// truncateText clips text to limit bytes without splitting a multi-byte rune.
func truncateText(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	truncated := text[:limit]
	for len(truncated) > 0 && !utf8.ValidString(truncated) {
		truncated = truncated[:len(truncated)-1]
	}
	return truncated + "... (truncated)"
}

// toolError answers a tool call with an error the model can see and recover
// from. Dropping the result instead would leave the assistant's tool_use block
// unanswered, which providers reject on the following turn.
func toolError(call sharedModel.ToolCall, reason string) sharedModel.ToolResult {
	return sharedModel.ToolResult{
		ToolCallId: call.ID,
		Name:       call.Name,
		IsError:    true,
		Content:    llm.TextBlocks(reason),
	}
}
