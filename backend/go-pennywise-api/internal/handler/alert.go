package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
)

type Alerts struct{ Service service.Alerts }

func (h Alerts) List(c *gin.Context) {
	list, err := h.Service.List(c.Request.Context())
	errorMap{fallback: "could not load reminders"}.answer(c, http.StatusOK, list, err)
}

func (h Alerts) ReadAll(c *gin.Context) { h.read(c, nil) }

func (h Alerts) Read(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		h.read(c, &id)
	}
}

func (h Alerts) read(c *gin.Context, id *uuid.UUID) {
	err := h.Service.Read(c.Request.Context(), id)
	errorMap{fallback: "could not save this"}.answer(c, http.StatusNoContent, nil, err)
}
