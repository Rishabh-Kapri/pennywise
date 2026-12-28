package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
)

type AIUsageHandler struct{ Service *service.AIUsageService }

// Summary is GET /ai-usage?days=30&tz=Asia/Kolkata.
func (h AIUsageHandler) Summary(c *gin.Context) {
	days, err := strconv.Atoi(c.DefaultQuery("days", "30"))
	if err != nil {
		refuse(c, http.StatusBadRequest, "invalid days")
		return
	}
	summary, err := h.Service.Summary(c.Request.Context(), days, c.Query("tz"))
	errorMap{cases: []errorCase{{service.ErrInvalidUsageWindow, http.StatusBadRequest, ""}}}.
		answer(c, http.StatusOK, summary, err)
}
