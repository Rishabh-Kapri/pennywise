package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// CategoryGoalHandler serves a category's target at /api/categories/:id/goal.
type CategoryGoalHandler struct{ Service service.CategoryGoalService }

var categoryGoalErrors = errorMap{cases: []errorCase{
	{model.ErrInvalidGoal, http.StatusBadRequest, ""},
	{service.ErrCategoryNotFound, http.StatusNotFound, ""},
	{service.ErrCategoryGoalNotFound, http.StatusNotFound, ""},
}}

// Upsert sets (or replaces) a category's target.
func (h CategoryGoalHandler) Upsert(c *gin.Context) {
	var body model.CategoryGoal
	if id, ok := pathUUID(c, "id", "invalid category id"); ok && bindJSON(c, &body) {
		goal, err := h.Service.Upsert(c.Request.Context(), id, body)
		categoryGoalErrors.answer(c, http.StatusOK, goal, err)
	}
}

// Delete removes a category's target.
func (h CategoryGoalHandler) Delete(c *gin.Context) {
	if id, ok := pathUUID(c, "id", "invalid category id"); ok {
		categoryGoalErrors.answer(c, http.StatusOK, gin.H{"goal": nil}, h.Service.Delete(c.Request.Context(), id))
	}
}
