package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type AgentHandler struct {
	Conversations service.AgentConversations
	Runs          service.AgentRuns
}

func (h AgentHandler) GetConversations(c *gin.Context) {
	conversations, err := h.Conversations.GetConversations(c.Request.Context())
	answer(c, http.StatusOK, conversations, err, http.StatusInternalServerError)
}

func (h AgentHandler) GetConversationMessages(c *gin.Context) {
	if id, ok := agentID(c, "id"); ok {
		messages, err := h.Conversations.GetConversationMessages(c.Request.Context(), id)
		answer(c, http.StatusOK, messages, err, http.StatusInternalServerError)
	}
}

// ConversationUsage is GET /agent/conversations/:id/usage.
func (h AgentHandler) ConversationUsage(c *gin.Context) {
	if id, ok := agentID(c, "id"); ok {
		usage, err := h.Conversations.ConversationUsage(c.Request.Context(), id)
		answer(c, http.StatusOK, usage, err, agentErrorStatus(err))
	}
}

// ChatModels is GET /agent/models: what the assistant can answer with.
func (h AgentHandler) ChatModels(c *gin.Context) {
	models, err := h.Runs.ChatModels(c.Request.Context())
	answer(c, http.StatusOK, models, err, http.StatusInternalServerError)
}

func (h AgentHandler) CreateRun(c *gin.Context) {
	var body model.AgentRunCreateRequest
	if bindJSON(c, &body) {
		run, err := h.Runs.CreateRun(c.Request.Context(), body)
		answer(c, http.StatusAccepted, run, err, agentErrorStatus(err))
	}
}

func (h AgentHandler) GetRun(c *gin.Context) {
	if id, ok := agentID(c, "id"); ok {
		run, err := h.Runs.GetRun(c.Request.Context(), id)
		answer(c, http.StatusOK, run, err, agentErrorStatus(err))
	}
}

func (h AgentHandler) CancelRun(c *gin.Context) {
	if id, ok := agentID(c, "id"); ok {
		run, err := h.Runs.CancelRun(c.Request.Context(), id)
		answer(c, http.StatusOK, run, err, agentErrorStatus(err))
	}
}

func (h AgentHandler) UpdateConversation(c *gin.Context) {
	var data model.AgentConversation
	if id, ok := agentID(c, "conversationId"); ok && bindJSON(c, &data) {
		err := h.Conversations.UpdateConversation(c.Request.Context(), id, data)
		answer(c, http.StatusOK, "updated", err, http.StatusInternalServerError)
	}
}

func (h AgentHandler) DeleteConversation(c *gin.Context) {
	if id, ok := agentID(c, "conversationId"); ok {
		err := h.Conversations.DeleteConversation(c.Request.Context(), id)
		answer(c, http.StatusOK, gin.H{"message": "conversation deleted"}, err, agentErrorStatus(err))
	}
}

func (h AgentHandler) UpdateConversationMessageContent(c *gin.Context) {
	var data []model.MessagePart
	id, ok := agentID(c, "messageId")
	if !ok || !bindJSON(c, &data) {
		return
	}
	if err := h.Conversations.UpdateConversationMessageContent(c.Request.Context(), id, data); err != nil {
		fail(c, http.StatusBadRequest, err)
	}
}

func (h AgentHandler) UpdateEntityMetadata(c *gin.Context) {
	var data map[string]any
	id, ok := agentID(c, "id")
	if !ok || !bindJSON(c, &data) {
		return
	}
	if data == nil {
		refuse(c, http.StatusBadRequest, "data is required")
		return
	}
	if len(data) == 0 {
		refuse(c, http.StatusBadRequest, "data is empty")
		return
	}
	if err := h.Conversations.UpdateEntityMetadata(c.Request.Context(), c.Param("entity"), id, data); err != nil {
		fail(c, http.StatusBadRequest, err)
	}
}

func agentID(c *gin.Context, name string) (uuid.UUID, bool) {
	return pathUUID(c, name, errs.New(errs.CodeInvalidArgument, "invalid query %s", name).Error())
}

func agentErrorStatus(err error) int {
	apiErr, ok := errors.AsType[*errs.Error](err)
	if !ok {
		return http.StatusBadGateway
	}
	switch apiErr.Code {
	case errs.CodeAgentRunNotFound, errs.CodeAgentConversationNotFound:
		return http.StatusNotFound
	case errs.CodeInvalidArgument:
		return http.StatusBadRequest
	case errs.CodeAgentDispatchFailed, errs.CodeAgentCancelFailed:
		return http.StatusBadGateway
	default:
		return http.StatusInternalServerError
	}
}
