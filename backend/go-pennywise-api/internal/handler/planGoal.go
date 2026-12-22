package handler

import (
	"net/http"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type PlanGoals struct{ Service service.PlanGoals }

func (h PlanGoals) List(c *gin.Context) {
	goals, err := h.Service.List(c.Request.Context())
	planAnswer(c, goals, err)
}

func (h PlanGoals) Options(c *gin.Context) {
	options, err := h.Service.Options(c.Request.Context())
	planAnswer(c, options, err)
}

func (h PlanGoals) save(c *gin.Context, id uuid.UUID, create bool) {
	var goal model.PlanGoal
	if err := c.ShouldBindJSON(&goal); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": service.ErrInvalidPlanGoal.Error()})
		return
	}
	planAnswer(c, gin.H{"id": id}, h.Service.Save(c.Request.Context(), id, goal, create))
}

func (h PlanGoals) Create(c *gin.Context) { h.save(c, uuid.New(), true) }

func (h PlanGoals) Update(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		h.save(c, id, false)
	}
}

func (h PlanGoals) Delete(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		planAnswer(c, gin.H{"deleted": true}, h.Service.Delete(c.Request.Context(), id))
	}
}

// Apply takes the targets by category exactly as they were shown.
func (h PlanGoals) Apply(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var in struct {
		Targets map[uuid.UUID]float64 `json:"targets"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid targets"})
		return
	}
	planAnswer(c, gin.H{"applied": true}, h.Service.Apply(c.Request.Context(), id, in.Targets))
}

type Health struct{ Service service.Health }

func (h Health) Get(c *gin.Context) {
	health, err := h.Service.Get(c.Request.Context())
	planAnswer(c, health, err)
}
