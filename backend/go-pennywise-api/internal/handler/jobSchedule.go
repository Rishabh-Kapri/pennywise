package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
)

type JobScheduleHandler struct{ Service *service.JobScheduleService }

func (h JobScheduleHandler) List(c *gin.Context) {
	list, err := h.Service.List(c.Request.Context())
	answer(c, http.StatusOK, list, err, http.StatusInternalServerError)
}
