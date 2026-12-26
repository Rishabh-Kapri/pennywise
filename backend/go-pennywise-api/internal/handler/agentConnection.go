package handler

import (
	"errors"
	"net/http"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// AgentConnections serves /api/agent-connections.
type AgentConnections struct{ Service service.AgentConnections }

type agentConnectionBody struct {
	Name    string             `json:"name"`
	Privacy model.AgentPrivacy `json:"privacy"`
}

func (h AgentConnections) fail(c *gin.Context, err error) {
	var known *errs.Error
	switch {
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "this agent isn't connected any more"})
	case errors.As(err, &known) && known.Code == errs.CodeInvalidArgument:
		c.JSON(http.StatusBadRequest, gin.H{"error": known.Message})
	default:
		logger.Logger(c.Request.Context()).Error("agent connections", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "couldn't save the connected agent"})
	}
}

func (h AgentConnections) List(c *gin.Context) {
	list, err := h.Service.List(c.Request.Context())
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

// Create answers with the key, the only time it is shown.
func (h AgentConnections) Create(c *gin.Context) {
	var body agentConnectionBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name and privacy are needed"})
		return
	}
	created, key, err := h.Service.Create(c.Request.Context(), body.Name, body.Privacy)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusCreated, gin.H{"connection": created, "key": key})
}

func (h AgentConnections) Update(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	var body agentConnectionBody
	if err != nil || c.ShouldBindJSON(&body) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name and privacy are needed"})
		return
	}
	updated, err := h.Service.Update(c.Request.Context(), id, body.Name, body.Privacy)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (h AgentConnections) Revoke(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	if err := h.Service.Revoke(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
