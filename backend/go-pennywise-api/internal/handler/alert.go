package handler

import (
	"net/http"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Alerts struct{ Service service.Alerts }

func (h Alerts) List(c *gin.Context) {
	list, err := h.Service.List(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load reminders"})
		return
	}
	c.JSON(http.StatusOK, list)
}

func (h Alerts) ReadAll(c *gin.Context) { h.read(c, nil) }

func (h Alerts) Read(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		h.read(c, &id)
	}
}

func (h Alerts) read(c *gin.Context, id *uuid.UUID) {
	if err := h.Service.Read(c.Request.Context(), id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not save this"})
		return
	}
	c.Status(http.StatusNoContent)
}
