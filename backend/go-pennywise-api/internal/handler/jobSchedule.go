package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
)

type JobScheduleHandler struct {
	Service *service.JobScheduleService
	Cleanup *service.JobCleanup
}

func (h JobScheduleHandler) List(c *gin.Context) {
	list, err := h.Service.List(c.Request.Context())
	answer(c, http.StatusOK, list, err, http.StatusInternalServerError)
}

// SetCleanup is PUT /api/jobs/cleanup: whether and how old jobs are cleared.
func (h JobScheduleHandler) SetCleanup(c *gin.Context) {
	var in service.JobCleanupSettings
	if err := c.ShouldBindJSON(&in); err != nil {
		refuse(c, http.StatusBadRequest, "invalid settings")
		return
	}
	view, err := h.Cleanup.Set(c.Request.Context(), in)
	answer(c, http.StatusOK, view, err, http.StatusInternalServerError)
}
