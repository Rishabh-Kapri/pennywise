package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// PipelineStepHandler serves the budget's pipeline settings
// (GET /pipelines, PUT and DELETE /pipelines/:pipeline/steps/:step).
type PipelineStepHandler struct{ Service *service.PipelineStepService }

func answerPipelineStep(c *gin.Context, step any, err error) {
	e, isAPIError := errors.AsType[*errs.Error](err)
	switch {
	case errors.Is(err, service.ErrUnknownPipelineStep):
		fail(c, http.StatusNotFound, err)
	case isAPIError && errs.HasCode(err, errs.CodePipelineInvalidOverride):
		// The message is written for the user; the code is for the client.
		c.JSON(http.StatusBadRequest, gin.H{"error": e.Message, "code": e.Code})
	default:
		answer(c, http.StatusOK, step, err, http.StatusInternalServerError)
	}
}

func (h PipelineStepHandler) List(c *gin.Context) {
	if budgetID, ok := currentBudget(c); ok {
		view, err := h.Service.List(c.Request.Context(), budgetID)
		answer(c, http.StatusOK, view, err, http.StatusInternalServerError)
	}
}

func (h PipelineStepHandler) Update(c *gin.Context) {
	var body service.UpdatePipelineStepRequest
	if budgetID, ok := currentBudget(c); ok && bindJSON(c, &body) {
		trimInPlace(body.Adapter)
		step, err := h.Service.Update(c.Request.Context(), budgetID, c.Param("pipeline"), pipeline.StepID(c.Param("step")), body)
		answerPipelineStep(c, step, err)
	}
}

func (h PipelineStepHandler) Reset(c *gin.Context) {
	if budgetID, ok := currentBudget(c); ok {
		step, err := h.Service.Reset(c.Request.Context(), budgetID, c.Param("pipeline"), pipeline.StepID(c.Param("step")))
		answerPipelineStep(c, step, err)
	}
}

func currentBudget(c *gin.Context) (uuid.UUID, bool) {
	budgetID, err := utils.BudgetIDFromContext(c.Request.Context())
	if err != nil {
		refuse(c, http.StatusBadRequest, "budget id required")
	}
	return budgetID, err == nil
}

func trimInPlace(s *string) {
	if s != nil {
		*s = strings.TrimSpace(*s)
	}
}
