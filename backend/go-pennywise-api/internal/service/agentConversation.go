package service

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// AgentConversations are a person's chats with the assistant in one budget.
type AgentConversations struct {
	Repo repository.AgentRepository
	Tx   repository.DBTxn
	// Stops ends the answer being written in a chat that is deleted.
	Stops RunStopper
}

func (s AgentConversations) GetConversations(ctx context.Context) ([]sharedModel.AgentConversation, error) {
	budgetID := utils.MustBudgetID(ctx)
	userID := utils.MustUserID(ctx)

	return s.Repo.GetAllConversations(ctx, userID, budgetID)
}

func (s AgentConversations) GetConversationMessages(
	ctx context.Context,
	id uuid.UUID,
) ([]sharedModel.ConversationMessage, error) {
	userID, budgetID, err := agentContext(ctx)
	if err != nil {
		return nil, err
	}
	// The conversation must be this user's, in this budget: the messages
	// query itself filters only by conversation id.
	if _, err := s.Repo.GetConversation(ctx, id, userID, budgetID); err != nil {
		return nil, wrapAgentRepoError(
			errs.CodeAgentConversationLookupFailed, "failed to get conversation", err)
	}
	return s.Repo.ListConversationMessages(ctx, id, nil)
}

// ConversationUsage is what the user's conversation cost, in all and per
// run. CodeAgentConversationNotFound for one that isn't theirs.
func (s AgentConversations) ConversationUsage(
	ctx context.Context,
	id uuid.UUID,
) (sharedModel.ConversationUsage, error) {
	userID, budgetID, err := agentContext(ctx)
	if err != nil {
		return sharedModel.ConversationUsage{}, err
	}
	if _, err := s.Repo.GetConversation(ctx, id, userID, budgetID); err != nil {
		return sharedModel.ConversationUsage{}, wrapAgentRepoError(
			errs.CodeAgentConversationLookupFailed, "failed to get conversation", err)
	}
	usage, err := s.Repo.ConversationUsage(ctx, budgetID, id)
	if err != nil {
		return usage, errs.Wrap(errs.CodeAgentConversationLookupFailed, "failed to total conversation usage", err)
	}
	return usage, nil
}

func (s AgentConversations) DeleteConversation(ctx context.Context, conversationID uuid.UUID) error {
	if s.Repo == nil {
		return errs.New(errs.CodeInternalError, "agent repository is not configured")
	}

	userID, budgetID, err := agentContext(ctx)
	if err != nil {
		return err
	}

	var runs []sharedModel.AgentRun
	err = s.Tx.Do(ctx, func(ctx context.Context) error {
		var err error
		if runs, err = s.Repo.GetAllConversationRuns(ctx, conversationID); err != nil {
			return err
		}
		return s.Repo.DeleteConversation(ctx, conversationID, userID, budgetID)
	})
	if err != nil {
		return err
	}
	// An answer being written for it has nowhere to go.
	for _, run := range runs {
		if terminalAgentRunStatus(run.Status) {
			continue
		}
		if err := s.Stops.Stop(ctx, run.ID); err != nil {
			logger.Logger(ctx).Warn("stop not announced", "runId", run.ID, "error", err)
		}
	}
	return nil
}

func (s AgentConversations) UpdateConversation(
	ctx context.Context,
	conversationID uuid.UUID,
	data sharedModel.AgentConversation,
) error {
	if err := requireInternalCaller(ctx); err != nil {
		return err
	}
	return s.Repo.UpdateConversation(ctx, conversationID, data)
}

func (s AgentConversations) UpdateConversationMessageContent(
	ctx context.Context,
	messageID uuid.UUID,
	content []sharedModel.MessagePart,
) error {
	if err := requireInternalCaller(ctx); err != nil {
		return err
	}
	return s.Repo.UpdateConversationMessageContent(ctx, messageID, content)
}

func (s AgentConversations) UpdateEntityMetadata(
	ctx context.Context,
	entity string,
	id uuid.UUID,
	data map[string]any,
) error {
	if err := requireInternalCaller(ctx); err != nil {
		return err
	}
	return s.Repo.UpdateEntityMetadata(ctx, entity, id, data)
}

// requireInternalCaller limits cipher's write-back routes (title, message
// parts, run metadata) to verified service calls. They address rows by id
// alone, so a user reaching them could write into anyone's conversation.
func requireInternalCaller(ctx context.Context) error {
	if !utils.VerifiedInternalFromContext(ctx) {
		return errs.NewWith(errs.CodeBudgetForbidden, "only internal callers may update agent records", errs.WithStatus(http.StatusForbidden))
	}
	return nil
}

func agentContext(ctx context.Context) (uuid.UUID, uuid.UUID, error) {
	userID, err := utils.UserIDFromContext(ctx)
	if err != nil {
		return uuid.Nil, uuid.Nil, errs.Wrap(errs.CodeInvalidArgument, "missing user context", err)
	}
	budgetID, err := utils.BudgetIDFromContext(ctx)
	if err != nil {
		return uuid.Nil, uuid.Nil, errs.Wrap(errs.CodeInvalidArgument, "missing budget context", err)
	}
	return userID, budgetID, nil
}

func wrapAgentRepoError(code errs.Code, message string, err error) error {
	if err == nil {
		return nil
	}
	if hasAgentErrorCode(err, errs.CodeAgentRunNotFound) || hasAgentErrorCode(err, errs.CodeAgentConversationNotFound) {
		return err
	}
	return errs.Wrap(code, message, err)
}

func hasAgentErrorCode(err error, code errs.Code) bool {
	apiErr, ok := errors.AsType[*errs.Error](err)
	return ok && apiErr.Code == code
}
