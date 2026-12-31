package agent

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/conversation"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// RunStore saves what a finished run leaves behind: its tool invocations and
// metric columns. repository.AgentRepository satisfies it.
type RunStore interface {
	RecordRunResult(ctx context.Context, result repository.RecordAgentRunResult) error
}

// RunSaver keeps what a finished run leaves behind.
type RunSaver struct {
	PennywiseAPI *transport.Client
	// RunStore saves each run's tool invocations and metrics. Without it a
	// run's tool calls aren't kept, so later runs can't replay them.
	RunStore RunStore
	// Observer remembers what finished runs said. May be nil.
	Observer *conversation.Observer
}

// finishedRun is what a run leaves behind. IDs are blank when the request had
// none.
type finishedRun struct {
	id             string
	conversationID string
	messageID      string
	traceID        string
	provider       string
	model          string
	budgetID       uuid.UUID
	userID         uuid.UUID

	enabledTools    []string
	promptVersion   string
	maxTokens       int
	stopReason      string // agent_runs.stop_reason
	messages        []sharedModel.AgentMessage
	messageParts    []sharedModel.MessagePart
	toolInvocations []sharedModel.ToolInvocation
}

// Save the answer before publishing completion or returning to the API.
// Optional metadata and memory must never block or suppress the answer.
func (s RunSaver) save(ctx context.Context, run finishedRun) error {
	finish, cancel := context.WithTimeout(utils.DetachedRequestContext(ctx), 15*time.Second)
	defer cancel()
	var saveErr error
	if s.PennywiseAPI != nil && run.conversationID != "" && run.messageID != "" {
		url := fmt.Sprintf("/api/agent/conversations/%s/message/%s", run.conversationID, run.messageID)
		_, saveErr = transport.Patch[any](finish, s.PennywiseAPI, url, nil, run.messageParts)
	}

	if run.id != "" {
		s.recordResult(finish, run)
		if s.PennywiseAPI != nil {
			go func() {
				background, stop := context.WithTimeout(utils.DetachedRequestContext(ctx), 10*time.Second)
				defer stop()
				_, err := transport.Patch[any](background, s.PennywiseAPI, "/api/agent/run/"+run.id+"/metadata", nil, map[string]any{
					"enabledTools": run.enabledTools,
					"maxTokens":    run.maxTokens,
					"traceId":      run.traceID,
				})
				if err != nil {
					logger.Logger(background).Error("failed to update run metadata", "error", err)
				}
			}()
		}
	}
	if saveErr != nil {
		return fmt.Errorf("saving chat answer: %w", saveErr)
	}
	if ctx.Err() == nil && run.stopReason != string(sharedModel.StopReasonError) &&
		s.Observer != nil && run.conversationID != "" {
		conversationID, err := uuid.Parse(run.conversationID)
		if err == nil {
			go s.Observer.OnRunPersisted(utils.DetachedRequestContext(ctx), conversation.AgentRunData{
				BudgetID:       run.budgetID,
				UserID:         run.userID,
				ConversationID: conversationID,
				Provider:       run.provider,
				Model:          run.model,
				Messages:       run.messages,
			})
		}
	}
	return nil
}

// recordResult saves the run's tool invocations and fills its metric columns.
// Failing to is logged: the user already has their answer.
func (s RunSaver) recordResult(ctx context.Context, run finishedRun) {
	if s.RunStore == nil {
		return
	}
	log := logger.Logger(ctx)
	runID, err := uuid.Parse(run.id)
	if err != nil {
		log.Error("run id is not a uuid, not recording the run's result", "runId", run.id, "error", err)
		return
	}
	if err := s.RunStore.RecordRunResult(ctx, repository.RecordAgentRunResult{
		RunID:           runID,
		BudgetID:        run.budgetID,
		StopReason:      run.stopReason,
		PromptVersion:   run.promptVersion,
		ToolInvocations: run.toolInvocations,
	}); err != nil {
		log.Error("recording the run's result failed", "runId", run.id, "error", err)
	}
}
