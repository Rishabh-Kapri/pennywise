package run

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"

	agentPrompts "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/context"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/conversation"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	agent "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/runtime"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	utils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// ClarifyError is returned by CreateRun when the router needs more information
// from the user before the agent can proceed.
type ClarifyError struct {
	Prompt string
}

func (e *ClarifyError) Error() string { return e.Prompt }

type RunReader interface {
	GetRun(ctx context.Context, userID, budgetID, id uuid.UUID) (*sharedModel.AgentRun, error)
}

// StopWatcher calls check when a run may have been cancelled, until ctx is done.
type StopWatcher interface {
	Watch(ctx context.Context, runID uuid.UUID, check func())
}

type runKey struct {
	user, budget, id uuid.UUID
}

type AgentService struct {
	runs   RunReader
	active sync.Map // runKey -> context.CancelFunc
	agent  *agent.Agent
	memory *conversation.ContextBuilder
	titles Titles
	stops  StopWatcher
}

func NewAgentService(a *agent.Agent, memory *conversation.ContextBuilder, titles Titles, runs RunReader, stops StopWatcher) *AgentService {
	return &AgentService{agent: a, memory: memory, titles: titles, runs: runs, stops: stops}
}

func messageText(blocks []sharedModel.ContentBlock) string {
	return llm.JoinText(blocks, "\n")
}

// AgentRunTimeout bounds one chat run end to end. The API waits a little
// longer than this for cipher's answer.
const AgentRunTimeout = 10 * time.Minute

// CancelRun interrupts the provider request on this instance. The API has
// already persisted cancellation, so retries and a different replica are safe.
func (s *AgentService) CancelRun(ctx context.Context, id uuid.UUID) error {
	userID, err := utils.UserIDFromContext(ctx)
	if err != nil {
		return err
	}
	key := runKey{userID, utils.MustBudgetID(ctx), id}
	if cancel, ok := s.active.Load(key); ok {
		cancel.(context.CancelFunc)()
	}
	return nil
}

// watchRun cancels the run on a Stop that reached another replica or whose
// cancel request was lost, and when its chat is deleted.
func (s *AgentService) watchRun(ctx context.Context, key runKey, cancel context.CancelFunc) {
	s.stops.Watch(ctx, key.id, func() {
		run, err := s.runs.GetRun(ctx, key.user, key.budget, key.id)
		if errs.HasCode(err, errs.CodeAgentRunNotFound) || err == nil && run.Status == sharedModel.AgentRunStatusCancelled {
			cancel()
		}
	})
}

func (s *AgentService) CreateRun(
	ctx context.Context,
	req sharedModel.AgentRunCreateRequest,
) (*sharedModel.AgentRun, error) {
	if req.RunID == nil || req.ConversationID == nil || req.MessageID == nil {
		return nil, &ClarifyError{Prompt: "runId, conversationId and messageId are required"}
	}
	userID, err := utils.UserIDFromContext(ctx)
	if err != nil {
		return nil, err
	}
	key := runKey{userID, utils.MustBudgetID(ctx), *req.RunID}
	ctx, cancel := context.WithTimeout(ctx, AgentRunTimeout)
	defer cancel()
	if _, exists := s.active.LoadOrStore(key, cancel); exists {
		return nil, fmt.Errorf("run already active")
	}
	defer s.active.Delete(key)

	// Register before reading so a concurrent Stop cannot fall in the gap.
	current, err := s.runs.GetRun(ctx, key.user, key.budget, key.id)
	if err != nil {
		return nil, err
	}
	if current.AgentKey != sharedModel.AgentKeyChat || current.ConversationID == nil || *current.ConversationID != *req.ConversationID {
		return nil, fmt.Errorf("invalid chat run")
	}
	if current.Status != sharedModel.AgentRunStatusRunning && current.Status != sharedModel.AgentRunStatusQueued {
		return current, nil
	}
	go s.watchRun(ctx, key, cancel)

	run, err := s.executeRun(ctx, req, key.budget, key.user)
	event := "run_completed"
	var message any = map[string]any{"runId": key.id}
	if err != nil || ctx.Err() != nil {
		run = &sharedModel.AgentRun{ID: key.id, Status: sharedModel.AgentRunStatusFailed}
		reason := "Penny could not finish this answer. Please try again."
		switch ctx.Err() {
		case context.Canceled:
			run.Status = sharedModel.AgentRunStatusCancelled
			event = "run_cancelled"
		case context.DeadlineExceeded:
			reason = "Penny timed out. Please try again."
		default:
			logger.Logger(ctx).Error("chat run failed", "runId", key.id, "status", errs.StatusOf(err))
		}
		if run.Status == sharedModel.AgentRunStatusFailed {
			run.Error = &reason
			event, message = "error", reason
		}
	} else {
		message = map[string]any{"runId": key.id, "stopReason": run.StopReason}
	}
	if req.Stream {
		// Redis must still receive the terminal event after the run deadline.
		finish, stop := context.WithTimeout(utils.DetachedRequestContext(ctx), 5*time.Second)
		defer stop()
		s.agent.Events.Publish(llmusage.WithAgentRun(finish, key.id), key.budget, key.user,
			req.ConversationID.String(), req.MessageID.String(), event, message)
	}
	return run, nil
}

func (s *AgentService) executeRun(
	ctx context.Context,
	req sharedModel.AgentRunCreateRequest,
	budgetID, userID uuid.UUID,
) (*sharedModel.AgentRun, error) {
	log := logger.Logger(ctx)
	chatReq := agentRunToChatRequest(req)
	// Every model call made for this run (turns, embeddings, the title) is
	// linked to it in llm_usage.
	ctx = llmusage.WithAgentRun(ctx, *req.RunID)

	messages, err := s.memory.PrepareContext(ctx, conversation.ContextRequest{
		Messages:       chatReq.Messages,
		BudgetID:       budgetID,
		UserID:         userID,
		ConversationID: *req.ConversationID,
	})
	if err != nil {
		log.Error("error while getting context from memory", "error", err)
		return nil, err
	}

	chatReq.Messages = messages
	chatReq.ChatType = sharedModel.ChatBotChatType

	systemPrompt := agent.SystemPrompt{
		Static:  agentPrompts.SystemPromptStatic,
		Dynamic: agentPrompts.SystemPromptDynamic,
		Args:    []any{time.Now().Format("Monday, 2 January 2006 (2006-01-02)")},
	}
	if learned := s.memory.GetWorkingMemory(ctx, budgetID, userID); learned != "" {
		systemPrompt.Dynamic += agentPrompts.LearnedPreferences
		systemPrompt.Args = append(systemPrompt.Args, learned)
	}

	res, err := s.agent.Run(ctx, chatReq, systemPrompt)
	if err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// generate conversation title if not present
	if req.ConversationID != nil &&
		deref(req.Title) == "" &&
		req.ConversationMetadata["titleSource"] == "auto" {

		ctxBackground := llmusage.WithAgentRun(utils.DetachedRequestContext(ctx), *req.RunID)
		go s.titles.update(ctxBackground, budgetID, userID, *req.ConversationID, chatReq.Provider, chatReq.Model, req.Message)
	}

	run := &sharedModel.AgentRun{
		ID:             *req.RunID,
		AgentKey:       deref(req.AgentKey),
		BudgetID:       &budgetID,
		ConversationID: req.ConversationID,
		Status:         sharedModel.AgentRunStatusCompleted,
		ModelProvider:  req.ModelProvider,
		ModelName:      req.ModelName,
		Temperature:    req.Temperature,
		MaxTokens:      req.MaxTokens,
	}
	if userID != uuid.Nil {
		run.UserID = &userID
	}
	if res != nil {
		stopReason := string(res.StopReason)
		run.StopReason = &stopReason
		if finalMessage := messageText(res.Message.Content); finalMessage != "" {
			run.FinalMessage = &finalMessage
		}
	}
	return run, nil
}
