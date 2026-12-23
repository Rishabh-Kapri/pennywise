package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/gin-gonic/gin"
)

type Forecasts struct{ Service service.Forecasts }

func (h Forecasts) Balances(c *gin.Context) {
	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	forecast, err := h.Service.Balances(c.Request.Context(), days, c.Query("everyday") == "true")
	planAnswer(c, forecast, err)
}

func (h Forecasts) Months(c *gin.Context) {
	count, _ := strconv.Atoi(c.DefaultQuery("count", "3"))
	months, err := h.Service.Months(c.Request.Context(), count)
	planAnswer(c, months, err)
}

func (h Forecasts) SetMinimum(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var in struct {
		Amount float64 `json:"amount"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid minimum balance"})
		return
	}
	planAnswer(c, gin.H{"saved": true}, h.Service.SetMinimum(c.Request.Context(), id, in.Amount))
}

func planAnswer(c *gin.Context, body any, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidForecast), errors.Is(err, service.ErrInvalidPlanGoal), errors.Is(err, service.ErrInvalidScenario):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, repository.ErrAuditConflict):
		c.JSON(http.StatusConflict, gin.H{"error": "one of these categories already holds another goal's money"})
	case errors.Is(err, service.ErrGoalMoved):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not work this out"})
	default:
		c.JSON(http.StatusOK, body)
	}
}
