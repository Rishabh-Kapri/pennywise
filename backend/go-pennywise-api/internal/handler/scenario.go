package handler

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type Scenarios struct{ Service service.Scenarios }

func (h Scenarios) List(c *gin.Context) {
	list, err := h.Service.List(c.Request.Context())
	planErrors.answer(c, http.StatusOK, list, err)
}

// Compare works out a scenario without keeping it. It's a GET with the
// assumptions as JSON in items, so people who can only view may use it.
func (h Scenarios) Compare(c *gin.Context) {
	var items []model.ScenarioItem
	if err := json.Unmarshal([]byte(c.Query("items")), &items); err != nil {
		fail(c, http.StatusBadRequest, service.ErrInvalidScenario)
		return
	}
	result, err := h.Service.Compare(c.Request.Context(), items)
	planErrors.answer(c, http.StatusOK, result, err)
}

func (h Scenarios) save(c *gin.Context, id uuid.UUID, create bool) {
	var in model.Scenario
	if bindJSONAs(c, &in, service.ErrInvalidScenario.Error()) {
		planErrors.answer(c, http.StatusOK, gin.H{"id": id}, h.Service.Save(c.Request.Context(), id, in, create))
	}
}

func (h Scenarios) Create(c *gin.Context) { h.save(c, uuid.New(), true) }

func (h Scenarios) Update(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		h.save(c, id, false)
	}
}

func (h Scenarios) Delete(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		planErrors.answer(c, http.StatusOK, gin.H{"deleted": true}, h.Service.Delete(c.Request.Context(), id))
	}
}
