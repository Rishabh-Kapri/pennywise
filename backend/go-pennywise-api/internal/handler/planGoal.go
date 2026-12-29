package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type PlanGoals struct{ Service service.PlanGoals }

func (h PlanGoals) List(c *gin.Context) {
	goals, err := h.Service.List(c.Request.Context())
	planErrors.answer(c, http.StatusOK, goals, err)
}

func (h PlanGoals) Options(c *gin.Context) {
	options, err := h.Service.Options(c.Request.Context())
	planErrors.answer(c, http.StatusOK, options, err)
}

func (h PlanGoals) save(c *gin.Context, id uuid.UUID, create bool) {
	var goal model.PlanGoal
	if bindJSONAs(c, &goal, service.ErrInvalidPlanGoal.Error()) {
		planErrors.answer(c, http.StatusOK, gin.H{"id": id}, h.Service.Save(c.Request.Context(), id, goal, create))
	}
}

func (h PlanGoals) Create(c *gin.Context) { h.save(c, uuid.New(), true) }

func (h PlanGoals) Update(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		h.save(c, id, false)
	}
}

func (h PlanGoals) Delete(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		planErrors.answer(c, http.StatusOK, gin.H{"deleted": true}, h.Service.Delete(c.Request.Context(), id))
	}
}

// Apply takes the targets by category exactly as they were shown.
func (h PlanGoals) Apply(c *gin.Context) {
	var in struct {
		Targets map[uuid.UUID]float64 `json:"targets"`
	}
	if id, ok := pathID(c, "id"); ok && bindJSONAs(c, &in, "invalid targets") {
		planErrors.answer(c, http.StatusOK, gin.H{"applied": true}, h.Service.Apply(c.Request.Context(), id, in.Targets))
	}
}

// Fund takes a category for a goal without one, and the amount as it was shown.
func (h PlanGoals) Fund(c *gin.Context) {
	var in struct {
		CategoryID uuid.UUID `json:"categoryId"`
		Amount     float64   `json:"amount"`
	}
	if id, ok := pathID(c, "id"); ok && bindJSONAs(c, &in, "invalid category or amount") {
		planErrors.answer(c, http.StatusOK, gin.H{"applied": true}, h.Service.Fund(c.Request.Context(), id, in.CategoryID, in.Amount))
	}
}

type Health struct{ Service service.Health }

func (h Health) Get(c *gin.Context) {
	health, err := h.Service.Get(c.Request.Context())
	planErrors.answer(c, http.StatusOK, health, err)
}
