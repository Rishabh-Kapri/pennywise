package handler

import (
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type AssetValuations struct{ Service service.AssetValuations }

func (h AssetValuations) List(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid account id"})
		return
	}
	values, err := h.Service.List(c.Request.Context(), id)
	if err != nil {
		c.JSON(500, gin.H{"error": "Could not load the asset's values"})
		return
	}
	c.JSON(200, values)
}

// Save sets the value on a date. A missing value removes it.
func (h AssetValuations) Save(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	var body struct {
		AsOf  string   `json:"asOf"`
		Value *float64 `json:"value"`
	}
	if err != nil || c.ShouldBindJSON(&body) != nil {
		c.JSON(400, gin.H{"error": "Invalid value"})
		return
	}
	err = h.Service.Save(c.Request.Context(), id, body.AsOf, body.Value)
	switch {
	case errors.Is(err, service.ErrInvalidValuation):
		c.JSON(400, gin.H{"error": err.Error()})
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(404, gin.H{"error": "Only asset accounts have a value"})
	case err != nil:
		c.JSON(500, gin.H{"error": "Could not save the value"})
	default:
		c.JSON(200, gin.H{"saved": true})
	}
}
