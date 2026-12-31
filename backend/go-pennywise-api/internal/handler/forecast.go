package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type Forecasts struct{ Service service.Forecasts }

// planErrors answers for every planning screen: forecast, goals, health, scenarios.
var planErrors = errorMap{cases: []errorCase{
	{service.ErrInvalidForecast, http.StatusBadRequest, ""},
	{service.ErrInvalidPlanGoal, http.StatusBadRequest, ""},
	{service.ErrInvalidScenario, http.StatusBadRequest, ""},
	{repository.ErrNotFound, http.StatusNotFound, ""},
	{repository.ErrAuditConflict, http.StatusConflict, "one of these accounts or categories already belongs to another goal"},
	{service.ErrGoalMoved, http.StatusConflict, ""},
}, fallback: "could not work this out"}

func (h Forecasts) Balances(c *gin.Context) {
	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	forecast, err := h.Service.Balances(c.Request.Context(), days, c.Query("everyday") == "true")
	planErrors.answer(c, http.StatusOK, forecast, err)
}

func (h Forecasts) Months(c *gin.Context) {
	count, _ := strconv.Atoi(c.DefaultQuery("count", "3"))
	months, err := h.Service.Months(c.Request.Context(), count)
	planErrors.answer(c, http.StatusOK, months, err)
}

func (h Forecasts) SetMinimum(c *gin.Context) {
	var in struct {
		Amount float64 `json:"amount"`
	}
	if id, ok := pathID(c, "id"); ok && bindJSONAs(c, &in, "invalid minimum balance") {
		planErrors.answer(c, http.StatusOK, gin.H{"saved": true}, h.Service.SetMinimum(c.Request.Context(), id, in.Amount))
	}
}
