package service

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
)

const (
	defaultAgentKey    = "chat"
	defaultTemperature = 0.2
	defaultMaxTokens   = 1024
)

type AgentClient interface {
	CreateRun(ctx context.Context, req sharedModel.AgentRunCreateRequest) (*sharedModel.AgentRun, error)
	GetRun(ctx context.Context, id uuid.UUID) (*sharedModel.AgentRun, error)
	CancelRun(ctx context.Context, id uuid.UUID) (*sharedModel.AgentRun, error)
}

type cipherAgentClient struct {
	client *transport.Client
}

func NewCipherAgentClient(client *transport.Client) AgentClient {
	return &cipherAgentClient{client: client}
}

func (c *cipherAgentClient) CreateRun(
	ctx context.Context,
	req sharedModel.AgentRunCreateRequest,
) (*sharedModel.AgentRun, error) {
	return transport.Post[*sharedModel.AgentRun](ctx, c.client, "/api/agent/runs", nil, req)
}

func (c *cipherAgentClient) GetRun(ctx context.Context, id uuid.UUID) (*sharedModel.AgentRun, error) {
	return transport.Get[*sharedModel.AgentRun](ctx, c.client, fmt.Sprintf("/api/agent/runs/%s", id.String()))
}

func (c *cipherAgentClient) CancelRun(ctx context.Context, id uuid.UUID) (*sharedModel.AgentRun, error) {
	return transport.Post[*sharedModel.AgentRun](
		ctx,
		c.client,
		fmt.Sprintf("/api/agent/runs/%s/cancel", id.String()),
		nil,
		nil,
	)
}

type AgentService interface {
	GetConversations(ctx context.Context) ([]sharedModel.AgentConversation, error)
	GetConversationMessages(ctx context.Context, id uuid.UUID) ([]sharedModel.ConversationMessage, error)
	// ConversationUsage is what the user's conversation cost, in all and per
	// run. CodeAgentConversationNotFound for one that isn't theirs.
	ConversationUsage(ctx context.Context, id uuid.UUID) (sharedModel.ConversationUsage, error)
	CreateRun(ctx context.Context, req sharedModel.AgentRunCreateRequest) (*sharedModel.AgentRun, error)
	GetRun(ctx context.Context, id uuid.UUID) (*sharedModel.AgentRun, error)
	CancelRun(ctx context.Context, id uuid.UUID) (*sharedModel.AgentRun, error)
	UpdateConversation(ctx context.Context, conversationID uuid.UUID, data sharedModel.AgentConversation) error
	DeleteConversation(ctx context.Context, conversationID uuid.UUID) error
	UpdateConversationMessageContent(ctx context.Context, messageID uuid.UUID, message []sharedModel.MessagePart) error
	UpdateEntityMetadata(ctx context.Context, entity string, id uuid.UUID, data map[string]any) error
}

type agentService struct {
	client AgentClient
	repo   repository.AgentRepository
	dbTxn  repository.DBTxn
}

func NewAgentService(client AgentClient, repo repository.AgentRepository, dbTxn repository.DBTxn) AgentService {
	return &agentService{dbTxn: dbTxn, client: client, repo: repo}
}

func (s *agentService) GetConversations(ctx context.Context) ([]sharedModel.AgentConversation, error) {
	budgetID := utils.MustBudgetID(ctx)
	userID := utils.MustUserID(ctx)

	return s.repo.GetAllConversations(ctx, userID, budgetID)
}

func (s *agentService) GetConversationMessages(
	ctx context.Context,
	id uuid.UUID,
) ([]sharedModel.ConversationMessage, error) {
	userID, budgetID, err := agentContext(ctx)
	if err != nil {
		return nil, err
	}
	// The conversation must be this user's, in this budget: the messages
	// query itself filters only by conversation id.
	if _, err := s.repo.GetConversation(ctx, id, userID, budgetID); err != nil {
		return nil, wrapAgentRepoError(
			errs.CodeAgentConversationLookupFailed, "failed to get conversation", err)
	}
	return s.repo.ListConversationMessages(ctx, id, nil)
}

func (s *agentService) ConversationUsage(
	ctx context.Context,
	id uuid.UUID,
) (sharedModel.ConversationUsage, error) {
	userID, budgetID, err := agentContext(ctx)
	if err != nil {
		return sharedModel.ConversationUsage{}, err
	}
	if _, err := s.repo.GetConversation(ctx, id, userID, budgetID); err != nil {
		return sharedModel.ConversationUsage{}, wrapAgentRepoError(
			errs.CodeAgentConversationLookupFailed, "failed to get conversation", err)
	}
	usage, err := s.repo.ConversationUsage(ctx, budgetID, id)
	if err != nil {
		return usage, errs.Wrap(errs.CodeAgentConversationLookupFailed, "failed to total conversation usage", err)
	}
	return usage, nil
}

func (s *agentService) CreateRun(
	ctx context.Context,
	req sharedModel.AgentRunCreateRequest,
) (*sharedModel.AgentRun, error) {
	if s.client == nil {
		return nil, errs.New(errs.CodeInternalError, "agent client is not configured")
	}
	if s.repo == nil {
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

	if req.Temperature == nil {
		req.Temperature = new(float64)
		*req.Temperature = defaultTemperature
	}
	if req.MaxTokens == nil {
		req.MaxTokens = new(int)
		*req.MaxTokens = defaultMaxTokens
	}
	if req.Metadata == nil {
		req.Metadata = map[string]any{
			"traceId": uuid.NewString(), "model": modelLabel(req),
			"maxTokens": *req.MaxTokens, "temperature": *req.Temperature,
		}
	}
	req.AgentKey = &agentKey

	// Commit the run and both message IDs before accepting the request. The
	// conversation lock also serializes the next message sequence allocation.
	var run *sharedModel.AgentRun
	err = s.dbTxn.Do(ctx, func(ctx context.Context) error {
		var err error
		var conversation *sharedModel.AgentConversation

		if req.ConversationID != nil {
			conversation, err = s.repo.GetConversationForUpdate(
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

			conversation, err = s.repo.CreateConversation(ctx, repository.CreateAgentConversationParams{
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

		req.PrevMessages, err = s.repo.ListConversationMessages(ctx, *req.ConversationID, nil)
		if err != nil {
			return wrapAgentRepoError(
				errs.CodeAgentMessageLookupFailed,
				"failed to get previous conversation messages",
				err,
			)
		}

		req.PrevRuns, err = s.repo.GetAllConversationRuns(ctx, *req.ConversationID)
		if err != nil {
			return wrapAgentRepoError(
				errs.CodeAgentRunLookupFailed,
				"failed to get previous conversation runs",
				err,
			)
		}

		run, err = s.repo.CreateRun(ctx, repository.CreateAgentRunParams{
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

		// create user message
		userMessageContent := []sharedModel.MessagePart{
			{Type: sharedModel.MessageTypeText, Content: &req.Message},
		}
		userMessageJSON, err := json.Marshal(userMessageContent)
		if err != nil {
			return errs.Wrap(errs.CodeInternalError, "failed to marshal user message", err)
		}

		_, err = s.repo.CreateConversationMessage(ctx, repository.CreateConversationMessageParams{
			ConversationID: conversation.ID,
			RunID:          &run.ID,
			Role:           sharedModel.RoleUser,
			Content:        json.RawMessage(userMessageJSON),
		})
		if err != nil {
			return wrapAgentRepoError(
				errs.CodeAgentMessageCreateFailed,
				"failed to create user conversation message",
				err,
			)
		}

		assistant, err := s.repo.CreateConversationMessage(ctx, repository.CreateConversationMessageParams{
			ConversationID: conversation.ID,
			RunID:          &run.ID,
			Role:           sharedModel.RoleAssistant,
			Content:        json.RawMessage("[]"),
		})
		if err != nil {
			return wrapAgentRepoError(errs.CodeAgentMessageCreateFailed, "failed to create assistant conversation message", err)
		}
		req.RunID, req.MessageID = &run.ID, &assistant.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	go s.continueRun(utils.DetachedRequestContext(ctx), req, budgetID)
	return run, nil
}

func (s *agentService) continueRun(ctx context.Context, req sharedModel.AgentRunCreateRequest, budgetID uuid.UUID) {
	log := logger.Logger(ctx)
	id := *req.RunID
	status := sharedModel.AgentRunStatusFailed
	message := ptrString("Penny could not finish this answer.")
	defer func() {
		if recover() != nil {
			log.Error("agent run panicked", "runId", id)
		}
		// A provider timeout must not also cancel the status write.
		finish, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if _, err := s.repo.UpdateRunStatus(finish, id, budgetID, status, message); err != nil {
			log.Error("failed to save chat outcome", "runId", id, "error", err)
		}
	}()

	dispatch, cancel := context.WithTimeout(ctx, agentRunDeadline)
	defer cancel()
	run, err := s.repo.UpdateRunStatus(dispatch, id, budgetID, sharedModel.AgentRunStatusRunning, nil)
	if err != nil {
		log.Error("failed to start agent run", "runId", id, "error", err)
		return
	}
	if terminalAgentRunStatus(run.Status) {
		// Stop won before dispatch.
		status, message = run.Status, run.Error
		return
	}

	result, err := s.client.CreateRun(dispatch, req)
	if err != nil {
		if dispatch.Err() == context.DeadlineExceeded {
			message = ptrString("Penny timed out. Please try again.")
		}
		log.Error("failed to dispatch agent run", "runId", id, "error", err)
		return
	}
	if result != nil && terminalAgentRunStatus(result.Status) {
		status, message = result.Status, result.Error
	}
}

func (s *agentService) GetRun(ctx context.Context, id uuid.UUID) (*sharedModel.AgentRun, error) {
	if s.repo == nil {
		return nil, errs.New(errs.CodeInternalError, "agent repository is not configured")
	}
	userID, budgetID, err := agentContext(ctx)
	if err != nil {
		return nil, err
	}
	return s.getRun(ctx, userID, budgetID, id)
}

func (s *agentService) CancelRun(ctx context.Context, id uuid.UUID) (*sharedModel.AgentRun, error) {
	if s.client == nil {
		return nil, errs.New(errs.CodeInternalError, "agent client is not configured")
	}
	if s.repo == nil {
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

	// Make cancellation durable first. Cipher checks this before starting and
	// periodically while running, even if Stop reaches a different replica.
	run, err = s.repo.UpdateRunStatus(ctx, id, budgetID, sharedModel.AgentRunStatusCancelled, nil)
	if err != nil {
		return nil, wrapAgentRepoError(errs.CodeAgentCancelFailed, "failed to cancel agent run", err)
	}
	if run.Status == sharedModel.AgentRunStatusCancelled {
		notify, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		if _, err := s.client.CancelRun(notify, id); err != nil {
			logger.Logger(ctx).Warn("immediate stop unavailable", "runId", id, "error", err)
		}
	}
	return run, nil
}

func (s *agentService) UpdateConversation(
	ctx context.Context,
	conversationID uuid.UUID,
	data sharedModel.AgentConversation,
) error {
	if err := requireInternalCaller(ctx); err != nil {
		return err
	}
	return s.repo.UpdateConversation(ctx, conversationID, data)
}

func (s *agentService) DeleteConversation(ctx context.Context, conversationID uuid.UUID) error {
	if s.repo == nil {
		return errs.New(errs.CodeInternalError, "agent repository is not configured")
	}

	userID, budgetID, err := agentContext(ctx)
	if err != nil {
		return err
	}

	return s.dbTxn.Do(ctx, func(ctx context.Context) error {
		return s.repo.DeleteConversation(ctx, conversationID, userID, budgetID)
	})
}

func (s *agentService) UpdateConversationMessageContent(
	ctx context.Context,
	messageID uuid.UUID,
	content []sharedModel.MessagePart,
) error {
	if err := requireInternalCaller(ctx); err != nil {
		return err
	}
	return s.repo.UpdateConversationMessageContent(ctx, messageID, content)
}

func (s *agentService) UpdateEntityMetadata(
	ctx context.Context,
	entity string,
	id uuid.UUID,
	data map[string]any,
) error {
	if err := requireInternalCaller(ctx); err != nil {
		return err
	}
	return s.repo.UpdateEntityMetadata(ctx, entity, id, data)
}

func (s *agentService) getRun(
	ctx context.Context,
	userID uuid.UUID,
	budgetID uuid.UUID,
	id uuid.UUID,
) (*sharedModel.AgentRun, error) {
	run, err := s.repo.GetRun(ctx, userID, budgetID, id)
	if err != nil {
		return nil, wrapAgentRepoError(errs.CodeAgentRunLookupFailed, "failed to get agent run", err)
	}

	if run.ConversationID != nil {
		conversation, err := s.repo.GetConversation(ctx, *run.ConversationID, userID, budgetID)
		if err != nil && !hasAgentErrorCode(err, errs.CodeAgentConversationNotFound) {
			return nil, wrapAgentRepoError(
				errs.CodeAgentConversationLookupFailed,
				"failed to get agent conversation",
				err,
			)
		}
		run.Conversation = conversation

		// for this run and conversation find all the messages
		messages, err := s.repo.ListConversationMessages(ctx, *run.ConversationID, &run.ID)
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

func normalizeAgentKey(agentKey *string) (string, error) {
	value := defaultAgentKey
	if agentKey != nil {
		value = strings.TrimSpace(*agentKey)
	}
	if value == "" {
		value = defaultAgentKey
	}
	if value != defaultAgentKey {
		return "", errs.New(errs.CodeInvalidArgument, "unsupported agent key")
	}
	return value, nil
}

func normalizeAgentModel(req *sharedModel.AgentRunCreateRequest) error {
	req.ModelProvider = trimOptionalString(req.ModelProvider)
	req.ModelName = trimOptionalString(req.ModelName)
	if (req.ModelProvider == nil) != (req.ModelName == nil) {
		return errs.New(errs.CodeInvalidArgument, "modelProvider and modelName must be provided together")
	}
	if req.Temperature != nil && *req.Temperature < 0 {
		return errs.New(errs.CodeInvalidArgument, "temperature must be non-negative")
	}
	if req.MaxTokens != nil && *req.MaxTokens <= 0 {
		return errs.New(errs.CodeInvalidArgument, "maxTokens must be greater than zero")
	}
	if req.MaxTokens != nil && *req.MaxTokens > maxAgentMaxTokens {
		return errs.New(errs.CodeInvalidArgument, "maxTokens must be at most %d", maxAgentMaxTokens)
	}
	if req.Temperature != nil && *req.Temperature > 2 {
		return errs.New(errs.CodeInvalidArgument, "temperature must be at most 2")
	}
	return nil
}

// agentRunDeadline is cipher's run timeout plus time to save the outcome.
const agentRunDeadline = 11 * time.Minute

// maxAgentMaxTokens caps what one chat turn may spend on the owner's key.
const maxAgentMaxTokens = 16384

// modelLabel names the run's model for metadata. Both fields are optional:
// without them cipher uses the owner's default chat model.
func modelLabel(req sharedModel.AgentRunCreateRequest) string {
	if req.ModelProvider == nil || req.ModelName == nil {
		return "default"
	}
	return *req.ModelProvider + "/" + *req.ModelName
}

func trimOptionalString(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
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
	var apiErr *errs.Error
	return stderrors.As(err, &apiErr) && apiErr.Code == code
}

func terminalAgentRunStatus(status sharedModel.AgentRunStatus) bool {
	switch status {
	case sharedModel.AgentRunStatusCompleted, sharedModel.AgentRunStatusFailed, sharedModel.AgentRunStatusCancelled:
		return true
	default:
		return false
	}
}

func ptrString(value string) *string {
	return &value
}
