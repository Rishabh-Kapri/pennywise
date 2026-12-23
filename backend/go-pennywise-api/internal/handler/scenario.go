package handler

import (
	"encoding/json"
	"net/http"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Scenarios struct{ Service service.Scenarios }

func (h Scenarios) List(c *gin.Context) {
	list, err := h.Service.List(c.Request.Context())
	planAnswer(c, list, err)
}

func (h Scenarios) read(c *gin.Context) (in model.Scenario, ok bool) {
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": service.ErrInvalidScenario.Error()})
		return in, false
	}
	return in, true
}

// Compare works out a scenario without keeping it. It's a GET with the
// assumptions as JSON in items, so people who can only view may use it.
func (h Scenarios) Compare(c *gin.Context) {
	var items []model.ScenarioItem
	if err := json.Unmarshal([]byte(c.Query("items")), &items); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": service.ErrInvalidScenario.Error()})
		return
	}
	result, err := h.Service.Compare(c.Request.Context(), items)
	planAnswer(c, result, err)
}

func (h Scenarios) Create(c *gin.Context) {
	if in, ok := h.read(c); ok {
		id := uuid.New()
		planAnswer(c, gin.H{"id": id}, h.Service.Save(c.Request.Context(), id, in, true))
	}
}

func (h Scenarios) Update(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if in, ok := h.read(c); ok {
		planAnswer(c, gin.H{"id": id}, h.Service.Save(c.Request.Context(), id, in, false))
	}
}

func (h Scenarios) Delete(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		planAnswer(c, gin.H{"deleted": true}, h.Service.Delete(c.Request.Context(), id))
	}
}
