package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/conversation"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/handler"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// The parts of one turn of a run: the model call, the tools it asks for and
// the messages both leave in the conversation.

// llmStep makes one model call, streaming its deltas to the chat UI when the
// run is streamed.
func (r *run) llmStep(ctx context.Context, req sharedModel.ChatRequest) (sharedModel.StepResult, error) {
	ctx = llmusage.WithPurpose(ctx, sharedModel.LLMPurposeAgentTurn)

	client, model, err := r.LLMResolver.Resolve(ctx, req.Provider, req.Model)
	if err != nil {
		return sharedModel.StepResult{}, err
	}
	req.Model = model
	req.Messages = r.fit(ctx, req)
	if req.MaxTokens == 0 && r.window > 0 {
		// Past this Ollama drops the start of the chat and lets the model go on for ever.
		req.MaxTokens = r.answerRoom()
	}
	conversationID := r.conversationID

	if !req.Stream {
		res, err := client.Chat(ctx, req, &conversationID)
		if err != nil {
			return sharedModel.StepResult{}, err
		}
		return sharedModel.StepResult{
			Text:       messageContentText(res.Message.Content),
			Reasoning:  res.Reasoning,
			ToolCalls:  res.Message.ToolCalls,
			Usage:      res.Usage,
			Model:      res.Model,
			StopReason: res.StopReason,
			MaxTokens:  req.MaxTokens,
		}, nil
	}

	ctx, stop := context.WithCancel(ctx)
	defer stop() // a model given up on would go on writing
	step := handler.ProcessStream(ctx, &req, client.Stream(ctx, req, &conversationID), handler.StreamHandler{
		OnTextDelta:      func(delta string) { r.reply.publish(ctx, "text_delta", delta) },
		OnReasoningDelta: func(delta string) { r.reply.publish(ctx, "reasoning_delta", delta) },
		OnToolCallStart: func(ctx context.Context, call sharedModel.ToolCall) {
			tool, err := r.Tools.GetTool(call.Name)
			if err != nil {
				logger.Logger(ctx).Error("tool not found", "toolName", call.Name, "error", err)
				return
			}
			// A tool without a name for the UI isn't shown there.
			if name := tool.GetNormalizedName(false); name != "" {
				r.reply.publish(ctx, "tool_call_start", toolCallEvent(call, name))
			}
		},
	})
	return step, step.Err
}

// maxAnswerRoom is kept free in the window for thinking and the reply.
const maxAnswerRoom = 4096

func (r *run) answerRoom() int { return min(maxAnswerRoom, r.window/4) }

// fit cuts what is sent to the model's window. The run itself keeps everything.
func (r *run) fit(ctx context.Context, req sharedModel.ChatRequest) []sharedModel.AgentMessage {
	if r.window == 0 {
		return req.Messages
	}
	fixed := 0
	for _, m := range req.Messages {
		if m.Role == sharedModel.RoleSystem {
			fixed += conversation.EstimateTokens(messageContentText(m.Content))
		}
	}
	if tools, err := json.Marshal(req.Tools); err == nil && len(req.Tools) > 0 {
		fixed += conversation.EstimateTokens(string(tools))
	}
	fitted := conversation.Fit(req.Messages, r.question, r.window-r.answerRoom()-fixed)
	if len(fitted) != len(req.Messages) {
		logger.Logger(ctx).Warn("left out earlier turns to fit the model's window", "messages", len(req.Messages)-len(fitted), "window", r.window)
	}
	return fitted
}

// finalAnswer takes one last turn with tools disabled, so a run that has used
// up its turns or tool calls still answers the user instead of surfacing an
// error.
func (r *run) finalAnswer(ctx context.Context, nudge, reason string) (*sharedModel.ChatResponse, error) {
	r.stopReason = reason
	req := r.nudgedRequest(nudge)
	req.Tools = nil
	req.ToolChoice = nil

	step, err := r.llmStep(ctx, req)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(step.Text) == "" {
		r.reply.addText(sharedModel.MessageTypeReasoning, step.Reasoning)
		return nil, errEmptyReply()
	}
	res := r.answer(ctx, step)
	res.StopReason = sharedModel.StopReasonEndTurn
	return res, nil
}

// nudgedRequest is the next request with nudge at its end. The nudge is
// deliberately not kept in the conversation: it is scaffolding and should not
// reach storage.
func (r *run) nudgedRequest(nudge string) sharedModel.ChatRequest {
	req := r.req
	req.Messages = append(slices.Clone(req.Messages), llm.TextMessage(sharedModel.RoleUser, nudge))
	return req
}

func errEmptyReply() error {
	return errs.New(errs.CodeInternalError, "llm ended its turn without an answer")
}

// answer ends the run with step's text as the reply.
func (r *run) answer(ctx context.Context, step sharedModel.StepResult) *sharedModel.ChatResponse {
	r.reply.addText(sharedModel.MessageTypeReasoning, step.Reasoning)
	r.reply.addText(sharedModel.MessageTypeText, step.Text)
	r.checkFigures(ctx, step.Text)
	res := r.response(step)
	res.Message.Sequence = r.sequence

	reply := res.Message
	reply.ToolCalls = nil
	r.req.Messages = append(r.req.Messages, reply)
	recordAgentSuccess(r.span, r.session, res, r.turns, r.toolCalls)
	return res
}

func (r *run) response(step sharedModel.StepResult) *sharedModel.ChatResponse {
	return &sharedModel.ChatResponse{
		Model: cmp.Or(step.Model, r.req.Model),
		Message: sharedModel.AgentMessage{
			Role:      sharedModel.RoleAssistant,
			Content:   contentBlocksFromText(step.Text),
			ToolCalls: step.ToolCalls,
		},
		Usage:      step.Usage,
		StopReason: step.StopReason,
	}
}

// addToolTurn adds the assistant message that asked for tools and the results
// answering it.
func (r *run) addToolTurn(step sharedModel.StepResult, results []sharedModel.ToolResult) {
	r.req.Messages = append(r.req.Messages, sharedModel.AgentMessage{
		Sequence:  r.sequence,
		Role:      sharedModel.RoleAssistant,
		Content:   contentBlocksFromText(step.Text),
		ToolCalls: step.ToolCalls,
		Reasoning: step.Reasoning,
	})
	for i := range results {
		r.req.Messages = append(r.req.Messages, sharedModel.AgentMessage{
			Sequence:   r.sequence,
			Role:       sharedModel.RoleTool,
			ToolResult: &results[i],
		})
	}
}

// runTools runs the calls of one turn, keeps and shows each, and returns their
// results in the order of calls, so they pair up.
func (r *run) runTools(ctx context.Context, calls []sharedModel.ToolCall) []sharedModel.ToolResult {
	runner := toolRunner{tools: r.Tools, telemetry: r.Telemetry}
	results := make([]sharedModel.ToolResult, 0, len(calls))
	for i, done := range runner.runAll(ctx, r.session, calls) {
		call := calls[i]
		results = append(results, done.result)
		r.traced = append(r.traced, traceTool(r.session, call, done.result))
		resultJSON, err := json.Marshal(done.result)
		if err != nil {
			logger.Logger(ctx).Error("error marshaling tool result", "tool", call.Name, "error", err)
			continue
		}
		r.toolInvocations = append(r.toolInvocations, newToolInvocation(
			len(r.toolInvocations)+1, r.turns, call, done.result.IsError, resultJSON, done.duration,
		))
		r.reply.addToolCall(ctx, call, done, resultJSON)
	}
	return results
}
