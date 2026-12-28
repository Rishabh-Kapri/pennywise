package handler

import (
	"errors"
	"net/http"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agentrun"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type AgentHandler struct {
	service *agentrun.AgentService
}

func NewAgentHandler(service *agentrun.AgentService) *AgentHandler {
	return &AgentHandler{service: service}
}

func (h *AgentHandler) CreateRun(c *gin.Context) {
	ctx := c.Request.Context()

	var req sharedModel.AgentRunCreateRequest
	if !bind(c, &req) {
		return
	}

	res, err := h.service.CreateRun(ctx, req)
	if err != nil {
		var clarify *agentrun.ClarifyError
		if errors.As(err, &clarify) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"clarify": clarify.Prompt})
			return
		}
		logger.Logger(ctx).Error("agent run creation failed", "error", err)
		// internal endpoint: return the real error so pennywise-api can store
		// it on the run and surface it to the UI
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, res)
}

func (h *AgentHandler) CancelRun(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || id == uuid.Nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid run ID"})
		return
	}
	if err := h.service.CancelRun(c.Request.Context(), id); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "missing user context"})
		return
	}
	c.Status(http.StatusNoContent)
}
