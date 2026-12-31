package agent

import (
	"context"
	"slices"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/tools"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/otelSDK"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

const agentSpanContentLimit = 20_000

const (
	toolBudgetExhaustedMessage = "Tool call budget exhausted for this run. This tool was not executed."

	toolBudgetNudge = "You have used the entire tool budget for this run, so no further tool calls will run. " +
		"Answer the user's question now using only the information already gathered. " +
		"If it is incomplete, say what you were able to determine and what is still missing."

	maxTurnsNudge = "You have reached the maximum number of turns for this run. " +
		"Answer the user's question now using only the information already gathered. " +
		"If it is incomplete, say what you were able to determine and what is still missing."

	// stuckNudge follows a reply that went round in circles or never got past thinking.
	stuckNudge = "Your last reply never got to an answer. Don't think it over again: call one tool now, or answer " +
		"with what you have. If you can't tell what the user means, ask them one short question."

	emptyReplyNudge = "Your last reply was empty. Answer the user's question now, calling a tool first only if you need one."
)

// Config is what an agent runs with.
type Config struct {
	LLMResolver llm.LLMResolver
	Tools       *tools.ToolRegistry
	Telemetry   *otelSDK.Telemetry
	// Events shows a streamed run in the chat as it happens.
	Events *ChatEvents
	Saver  RunSaver
	// Names lists the user's own names for the prompt, so a small model needn't
	// look them up. Only a model on their own server gets them.
	Names func(ctx context.Context) (string, error)
	// MaxTurns caps the agent loop and MaxToolCalls the tools a run executes.
	// Zero or less takes the default, so an unset config can't skip the loop.
	MaxTurns     int
	MaxToolCalls int
}

const (
	defaultMaxTurns     = 10
	defaultMaxToolCalls = 10
)

type Agent struct {
	Config
}

func NewAgent(cfg Config) *Agent {
	if cfg.MaxTurns <= 0 {
		cfg.MaxTurns = defaultMaxTurns
	}
	if cfg.MaxToolCalls <= 0 {
		cfg.MaxToolCalls = defaultMaxToolCalls
	}
	return &Agent{cfg}
}

// namesFor is the end of the system prompt for a model on the user's own server.
func (a *Agent) namesFor(ctx context.Context, client *llm.ObservedLLM) string {
	if a.Names == nil || client == nil || !client.Local() {
		return ""
	}
	names, err := a.Names(ctx)
	if err != nil {
		logger.Logger(ctx).Warn("couldn't list the budget's names for the chat", "status", errs.StatusOf(err))
	}
	return names
}

func messageContentText(blocks []sharedModel.ContentBlock) string {
	return llm.JoinText(blocks, "\n\n")
}

func contentBlocksFromText(text string) []sharedModel.ContentBlock {
	if text == "" {
		return nil
	}
	return llm.TextBlocks(text)
}

func nextAgentMessageSequence(messages []sharedModel.AgentMessage) int {
	maxSequence := 0
	for _, msg := range messages {
		if msg.Role != sharedModel.RoleSystem {
			maxSequence = max(maxSequence, msg.Sequence)
		}
	}
	return maxSequence + 1
}

// run is one agent run in progress.
type run struct {
	*Agent
	// req.Messages is the conversation so far, this run's messages included.
	req     sharedModel.ChatRequest
	session *privacy.Session
	span    trace.Span
	reply   reply
	// sequence is shared by every message the run adds.
	sequence  int
	turns     int
	toolCalls int
	traced    []tracedTool
	// question is the sequence of the user's question. window is how many tokens a call may take in all, 0 for no limit of ours.
	question, window int
	// finishedRun fills up as the run goes; Run completes and saves it.
	finishedRun
}

// Run answers req, calling tools as the model asks for them, until it gives an
// answer or runs out of turns or tool calls.
func (a *Agent) Run(
	ctx context.Context,
	req sharedModel.ChatRequest,
	prompt SystemPrompt,
) (res *sharedModel.ChatResponse, err error) {
	budgetID, userID := utils.MustBudgetID(ctx), utils.MustUserID(ctx)

	ctx, span := a.Telemetry.TraceStartWithScope(ctx, otelSDK.AgentScope, "agent.run")
	span.SetAttributes(attribute.String("langfuse.observation.type", "agent"))
	log := logger.Logger(ctx)

	log.Info("LLM run started", "model", req.Model, "messages", len(req.Messages))

	req.Messages = slices.Clone(req.Messages)
	r := &run{
		Agent:    a,
		req:      req,
		session:  privacy.Strict(),
		span:     span,
		sequence: nextAgentMessageSequence(req.Messages),
		question: nextAgentMessageSequence(req.Messages) - 1,
		finishedRun: finishedRun{
			id:              req.Metadata["runId"],
			conversationID:  req.Metadata["conversationId"],
			messageID:       req.Metadata["messageId"],
			traceID:         span.SpanContext().TraceID().String(),
			budgetID:        budgetID,
			userID:          userID,
			enabledTools:    []string{},
			maxTokens:       req.MaxTokens,
			toolInvocations: []sharedModel.ToolInvocation{},
		},
	}
	// The run's own spans are filtered the way the model's calls are.
	client, _, resolveErr := a.LLMResolver.Resolve(ctx, req.Provider, req.Model)
	if resolveErr == nil {
		r.session = client.Privacy(llmusage.WithPurpose(ctx, sharedModel.LLMPurposeAgentTurn))
		r.window = client.ContextWindow()
	} else {
		client = nil
	}
	r.reply = reply{
		budgetID: budgetID, userID: userID, conversationID: r.conversationID, messageID: r.messageID,
		parts: []sharedModel.MessagePart{},
	}
	if req.Stream {
		r.reply.events = a.Events
	}
	if r.id != "" {
		span.SetAttributes(attribute.String("langfuse.trace.metadata.run_id", r.id))
	}
	if r.conversationID != "" {
		span.SetAttributes(attribute.String("langfuse.session.id", r.conversationID))
	}
	span.SetAttributes(attribute.String("langfuse.user.id", userID.String()))

	defer func() {
		defer span.End()
		recordAgentReasoning(span, r.session, r.reply.parts)
		recordTracedTools(span, r.traced)
		if err != nil || r.stopReason == "" {
			r.stopReason = string(sharedModel.StopReasonError)
		}
		r.messages, r.messageParts = r.req.Messages, r.reply.parts
		r.provider, r.model = r.req.Provider, r.req.Model
		// Publish a terminal event only after the answer is visible to the API.
		if saveErr := a.Saver.save(ctx, r.finishedRun); err == nil {
			err = saveErr
		}
		if err != nil {
			setSpanError(span, err)
		}
	}()

	if registered := a.Tools.GetAllTools(); len(registered) > 0 {
		r.req.Tools = make([]sharedModel.ToolDefiniton, 0, len(registered))
		for _, tool := range registered {
			r.req.Tools = append(r.req.Tools, tool.Definition())
			r.enabledTools = append(r.enabledTools, tool.Definition().Name)
		}
		log.Info("enriching with tools", "tools", r.enabledTools)
	}
	if system, ok := prompt.message(); ok {
		if names := a.namesFor(ctx, client); names != "" {
			system.Content = append(system.Content, sharedModel.ContentBlock{Type: "text", Text: names})
		}
		r.req.Messages = slices.Insert(r.req.Messages, 0, system)
	}
	recordAgentRunStart(span, r.session, r.req, a.MaxTurns, a.MaxToolCalls)

	r.promptVersion = PromptVersion(prompt, r.req.Tools)
	return r.loop(llmusage.WithPromptVersion(ctx, r.promptVersion))
}

func (r *run) loop(ctx context.Context) (*sharedModel.ChatResponse, error) {
	log := logger.Logger(ctx)
	nudge := ""

	for r.turns < r.MaxTurns {
		r.turns++
		recordAgentTurn(r.span, r.turns, len(r.req.Messages), r.toolCalls)

		req := r.req
		if nudge != "" {
			req = r.nudgedRequest(nudge)
		}
		if nudge == stuckNudge && r.window > 0 {
			req.ReasoningEffort = "low" // no thinking, on Ollama
		}
		step, err := r.llmStep(ctx, req)
		if err != nil {
			return nil, err
		}
		if step.Model == "lumo-lite" {
			// Keep using the quota fallback for subsequent tool turns and the final answer.
			r.req.Model = "lumo-lite"
		}

		r.stopReason = string(step.StopReason)
		if step.MaxTokens > 0 {
			r.maxTokens = step.MaxTokens
		}
		r.span.SetAttributes(attribute.String("agent.stop_reason", string(step.StopReason)))

		switch step.StopReason {
		case sharedModel.StopReasonToolUse:
			r.reply.addText(sharedModel.MessageTypeReasoning, step.Reasoning)
			r.reply.addText(sharedModel.MessageTypeText, step.Text)
			if len(step.ToolCalls) == 0 {
				return r.response(step), errs.New(errs.CodeInternalError, "llm requested tool use but returned no tool calls")
			}
			recordToolCallsRequested(r.span, r.turns, len(step.ToolCalls))

			// Out of tool budget. Answer the requested calls with errors rather than
			// dropping them — an unanswered tool_use block is rejected by the provider
			// on the next turn — then let the model finish from what it has.
			if r.toolCalls+len(step.ToolCalls) > r.MaxToolCalls {
				log.Warn(
					"agent exceeded max tool calls, forcing final answer",
					"totalToolCalls", r.toolCalls,
					"requested", len(step.ToolCalls),
					"maxToolCalls", r.MaxToolCalls,
				)
				refused := make([]sharedModel.ToolResult, 0, len(step.ToolCalls))
				for _, call := range step.ToolCalls {
					refused = append(refused, toolError(call, toolBudgetExhaustedMessage))
				}
				asked := r.req.Messages
				r.addToolTurn(step, refused)
				res, err := r.finalAnswer(ctx, toolBudgetNudge, sharedModel.RunStopReasonMaxToolCalls)
				if err != nil {
					// Memory shouldn't learn from calls that never ran or got an answer.
					r.req.Messages = asked
				}
				return res, err
			}

			r.addToolTurn(step, r.runTools(ctx, step.ToolCalls))
			r.toolCalls += len(step.ToolCalls)
			r.span.SetAttributes(attribute.Int("agent.total_tool_calls", r.toolCalls))

		case sharedModel.StopReasonEndTurn:
			// Small models sometimes think and then stop without a word. Ask once more.
			if strings.TrimSpace(step.Text) == "" {
				r.reply.addText(sharedModel.MessageTypeReasoning, step.Reasoning)
				if nudge != "" {
					return r.response(step), errEmptyReply()
				}
				log.Warn("llm ended its turn without an answer, asking again", "turn", r.turns)
				nudge = emptyReplyNudge
				continue
			}
			res := r.answer(ctx, step)
			log.Info("llm response done: run loop is closing", "turn", r.turns,
				"toolCalls", r.toolCalls, "stopReason", res.StopReason, "answerBytes", len(step.Text),
				"inputTokens", res.Usage.InputTokens, "outputTokens", res.Usage.OutputTokens)
			return res, nil

		case sharedModel.StopReasonMaxTokens:
			// The reply was cut short. Partial text is more useful to the user than an
			// error, so return it; only fail when there is nothing at all to show.
			if strings.TrimSpace(step.Text) == "" {
				r.reply.addText(sharedModel.MessageTypeReasoning, step.Reasoning)
				if nudge == "" {
					log.Warn("llm used up its tokens without an answer, asking again", "turn", r.turns)
					nudge = stuckNudge
					continue
				}
				return r.response(step), errs.New(errs.CodeInternalError, "llm max tokens reached before producing any output")
			}
			log.Warn("llm hit max tokens, returning truncated answer", "turn", r.turns)
			return r.answer(ctx, step), nil

		case sharedModel.StopReasonRepeating:
			r.reply.addText(sharedModel.MessageTypeReasoning, step.Reasoning)
			r.reply.addText(sharedModel.MessageTypeText, step.Text)
			if nudge != "" {
				return r.response(step), errs.New(errs.CodeInternalError, "llm kept repeating itself")
			}
			nudge = stuckNudge

		case sharedModel.StopReasonError:
			err := errs.New(errs.CodeInternalError, "llm responded with error")
			if step.Err != nil {
				err = errs.Wrap(errs.CodeInternalError, "llm responded with error", step.Err)
			}
			log.Error("llm responded with error", "status", errs.StatusOf(err))
			return r.response(step), err

		default:
			return r.response(step), errs.New(errs.CodeInternalError, "unsupported stop reason: %s", step.StopReason)
		}
	}

	// Turn budget exhausted. Messages already end with a complete tool_use /
	// tool_result pairing here, so one tools-disabled turn can still answer.
	log.Warn("agent exceeded max turns, forcing final answer", "maxTurns", r.MaxTurns)
	return r.finalAnswer(ctx, maxTurnsNudge, sharedModel.RunStopReasonMaxTurns)
}
