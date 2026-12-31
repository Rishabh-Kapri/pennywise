package service

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// agentRunDeadline is cipher's run timeout plus time to save the outcome.
const agentRunDeadline = 11 * time.Minute

// AgentRuns asks the assistant for an answer, and follows and cancels the run.
type AgentRuns struct {
	Client *AgentClient
	Repo   repository.AgentRepository
	Tx     repository.DBTxn
	Models usableModels
	// Stops reaches the cipher instance answering a run, whichever it is.
	Stops     RunStopper
	Websocket WebsocketService
}

// RunStopper tells whoever answers a chat run that it was cancelled.
type RunStopper interface {
	Stop(ctx context.Context, runID uuid.UUID) error
}

func (s AgentRuns) CreateRun(
	ctx context.Context,
	req sharedModel.AgentRunCreateRequest,
) (*sharedModel.AgentRun, error) {
	if s.Client == nil {
		return nil, errs.New(errs.CodeInternalError, "agent client is not configured")
	}
	if s.Repo == nil {
		return nil, errs.New(errs.CodeInternalError, "agent repository is not configured")
	}

	req.Message = strings.TrimSpace(req.Message)
	if req.Message == "" {
		return nil, errs.New(errs.CodeInvalidArgument, "message is required")
	}

	userID, budgetID, err := agentContext(ctx)
	if err != nil {
		return nil, err
	}

	agentKey, err := normalizeAgentKey(req.AgentKey)
	if err != nil {
		return nil, err
	}
	if err := normalizeAgentModel(&req); err != nil {
		return nil, err
	}
	if err := s.chooseModel(ctx, &req); err != nil {
		return nil, err
	}

	if req.Temperature == nil {
		req.Temperature = new(defaultTemperature)
	}
	if req.Metadata == nil {
		req.Metadata = map[string]any{
			"traceId": uuid.NewString(), "model": modelLabel(req),
			"temperature": *req.Temperature,
		}
		if req.MaxTokens != nil {
			req.Metadata["maxTokens"] = *req.MaxTokens
		}
	}
	req.AgentKey = &agentKey

	// Commit the run and both message IDs before accepting the request. The
	// conversation lock also serializes the next message sequence allocation.
	var run *sharedModel.AgentRun
	err = s.Tx.Do(ctx, func(ctx context.Context) error {
		var err error
		var conversation *sharedModel.AgentConversation

		if req.ConversationID != nil {
			conversation, err = s.Repo.GetConversationForUpdate(
				ctx,
				*req.ConversationID,
				userID,
				budgetID,
				agentKey,
			)
			if err != nil {
				return wrapAgentRepoError(
					errs.CodeAgentConversationLookupFailed,
					"failed to get agent conversation",
					err,
				)
			}

			req.ConversationMetadata = conversation.Metadata
			// Carry the stored title forward. Clients do not echo it back on
			// follow-up messages, and cipher only auto-titles when the request
			// arrives without one -- leaving this nil re-generates the title on
			// every message of the conversation.
			req.Title = conversation.Title
		} else {
			conversationMetadata := req.ConversationMetadata

			if conversationMetadata == nil {
				conversationMetadata = map[string]any{}
				conversationMetadata["defaultModel"] = modelLabel(req)
			}
			if req.Title == nil {
				conversationMetadata["titleSource"] = "auto"
			}

			conversation, err = s.Repo.CreateConversation(ctx, repository.CreateAgentConversationParams{
				UserID:   userID,
				BudgetID: budgetID,
				AgentKey: agentKey,
				Title:    trimOptionalString(req.Title),
				Metadata: conversationMetadata,
			})
			if err != nil {
				return wrapAgentRepoError(
					errs.CodeAgentConversationCreateFailed,
					"failed to create agent conversation",
					err,
				)
			}

			req.ConversationID = &conversation.ID
			req.ConversationMetadata = conversationMetadata
		}

		req.PrevMessages, err = s.Repo.ListConversationMessages(ctx, *req.ConversationID, nil)
		if err != nil {
			return wrapAgentRepoError(
				errs.CodeAgentMessageLookupFailed,
				"failed to get previous conversation messages",
				err,
			)
		}

		req.PrevRuns, err = s.Repo.GetAllConversationRuns(ctx, *req.ConversationID)
		if err != nil {
			return wrapAgentRepoError(
				errs.CodeAgentRunLookupFailed,
				"failed to get previous conversation runs",
				err,
			)
		}

		run, err = s.Repo.CreateRun(ctx, repository.CreateAgentRunParams{
			UserID:         userID,
			BudgetID:       budgetID,
			AgentKey:       agentKey,
			ConversationID: conversation.ID,
			ModelProvider:  req.ModelProvider,
			ModelName:      req.ModelName,
			Temperature:    req.Temperature,
			MaxTokens:      req.MaxTokens,
			Metadata:       req.Metadata,
		})
		if err != nil {
			return wrapAgentRepoError(errs.CodeAgentRunCreateFailed, "failed to create agent run", err)
		}

		_, err = s.createMessage(ctx, conversation.ID, run.ID, sharedModel.RoleUser, "user",
			[]sharedModel.MessagePart{{Type: sharedModel.MessageTypeText, Content: &req.Message}})
		if err != nil {
			return err
		}
		assistant, err := s.createMessage(ctx, conversation.ID, run.ID, sharedModel.RoleAssistant, "assistant", []sharedModel.MessagePart{})
		if err != nil {
			return err
		}
		req.RunID, req.MessageID = &run.ID, &assistant.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	go s.continueRun(utils.DetachedRequestContext(ctx), req, budgetID, userID)
	return run, nil
}

func (s AgentRuns) continueRun(ctx context.Context, req sharedModel.AgentRunCreateRequest, budgetID, userID uuid.UUID) {
	log := logger.Logger(ctx)
	id := *req.RunID
	status := sharedModel.AgentRunStatusFailed
	message := new("Penny could not finish this answer.")
	defer func() {
		if recover() != nil {
			log.Error("agent run panicked", "runId", id)
		}
		// A provider timeout must not also cancel the status write.
		finish, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if _, err := s.Repo.UpdateRunStatus(finish, id, budgetID, status, message); err != nil {
			log.Error("failed to save chat outcome", "runId", id, "error", err)
		}
		ended := sharedModel.AgentRunEnded{RunID: id}
		if err := s.Websocket.NotifyUser(finish, budgetID, userID, sharedModel.EventAgentRunEnded, ended); err != nil {
			log.Warn("chat outcome not sent", "runId", id, "error", err)
		}
	}()

	dispatch, cancel := context.WithTimeout(ctx, agentRunDeadline)
	defer cancel()
	run, err := s.Repo.UpdateRunStatus(dispatch, id, budgetID, sharedModel.AgentRunStatusRunning, nil)
	if err != nil {
		log.Error("failed to start agent run", "runId", id, "error", err)
		return
	}
	if terminalAgentRunStatus(run.Status) {
		// Stop won before dispatch.
		status, message = run.Status, run.Error
		return
	}

	result, err := s.Client.CreateRun(dispatch, req)
	if err != nil {
		if dispatch.Err() == context.DeadlineExceeded {
			message = new("Penny timed out. Please try again.")
		}
		log.Error("failed to dispatch agent run", "runId", id, "error", err)
		return
	}
	if result != nil && terminalAgentRunStatus(result.Status) {
		status, message = result.Status, result.Error
	}
}

// createMessage saves one message of a run; who names its author in errors.
func (s AgentRuns) createMessage(
	ctx context.Context,
	conversationID, runID uuid.UUID,
	role sharedModel.Role,
	who string,
	parts []sharedModel.MessagePart,
) (*sharedModel.ConversationMessage, error) {
	content, err := json.Marshal(parts)
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "failed to marshal "+who+" message", err)
	}
	message, err := s.Repo.CreateConversationMessage(ctx, repository.CreateConversationMessageParams{
		ConversationID: conversationID,
		RunID:          &runID,
		Role:           role,
		Content:        content,
	})
	return message, wrapAgentRepoError(
		errs.CodeAgentMessageCreateFailed, "failed to create "+who+" conversation message", err)
}

func (s AgentRuns) GetRun(ctx context.Context, id uuid.UUID) (*sharedModel.AgentRun, error) {
	if s.Repo == nil {
		return nil, errs.New(errs.CodeInternalError, "agent repository is not configured")
	}
	userID, budgetID, err := agentContext(ctx)
	if err != nil {
		return nil, err
	}
	return s.getRun(ctx, userID, budgetID, id)
}

func (s AgentRuns) CancelRun(ctx context.Context, id uuid.UUID) (*sharedModel.AgentRun, error) {
	if s.Client == nil {
		return nil, errs.New(errs.CodeInternalError, "agent client is not configured")
	}
	if s.Repo == nil {
		return nil, errs.New(errs.CodeInternalError, "agent repository is not configured")
	}
	userID, budgetID, err := agentContext(ctx)
	if err != nil {
		return nil, err
	}

	run, err := s.getRun(ctx, userID, budgetID, id)
	if err != nil {
		return nil, err
	}
	if terminalAgentRunStatus(run.Status) {
		return run, nil
	}

	if run.AgentKey != sharedModel.AgentKeyChat {
		return nil, errs.New(errs.CodeAgentRunNotFound, "agent run not found")
	}

	// Make cancellation durable first. Cipher reads it before starting, and
	// again when told of a Stop.
	run, err = s.Repo.UpdateRunStatus(ctx, id, budgetID, sharedModel.AgentRunStatusCancelled, nil)
	if err != nil {
		return nil, wrapAgentRepoError(errs.CodeAgentCancelFailed, "failed to cancel agent run", err)
	}
	if run.Status == sharedModel.AgentRunStatusCancelled {
		notify, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		if err := s.Stops.Stop(notify, id); err != nil {
			logger.Logger(ctx).Warn("stop not announced", "runId", id, "error", err)
		}
		if _, err := s.Client.CancelRun(notify, id); err != nil {
			logger.Logger(ctx).Warn("immediate stop unavailable", "runId", id, "error", err)
		}
	}
	return run, nil
}

func (s AgentRuns) getRun(
	ctx context.Context,
	userID uuid.UUID,
	budgetID uuid.UUID,
	id uuid.UUID,
) (*sharedModel.AgentRun, error) {
	run, err := s.Repo.GetRun(ctx, userID, budgetID, id)
	if err != nil {
		return nil, wrapAgentRepoError(errs.CodeAgentRunLookupFailed, "failed to get agent run", err)
	}

	if run.ConversationID != nil {
		conversation, err := s.Repo.GetConversation(ctx, *run.ConversationID, userID, budgetID)
		if err != nil && !hasAgentErrorCode(err, errs.CodeAgentConversationNotFound) {
			return nil, wrapAgentRepoError(
				errs.CodeAgentConversationLookupFailed,
				"failed to get agent conversation",
				err,
			)
		}
		run.Conversation = conversation

		// for this run and conversation find all the messages
		messages, err := s.Repo.ListConversationMessages(ctx, *run.ConversationID, &run.ID)
		if err != nil {
			return nil, wrapAgentRepoError(
				errs.CodeAgentMessageLookupFailed,
				"failed to list conversation messages",
				err,
			)
		}
		run.Messages = messages
	}

	return run, nil
}

func terminalAgentRunStatus(status sharedModel.AgentRunStatus) bool {
	switch status {
	case sharedModel.AgentRunStatusCompleted, sharedModel.AgentRunStatusFailed, sharedModel.AgentRunStatusCancelled:
		return true
	}
	return false
}
