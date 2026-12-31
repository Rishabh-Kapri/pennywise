package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type AssetValuations struct{ Service service.AssetValuations }

func (h AssetValuations) List(c *gin.Context) {
	if id, ok := pathUUID(c, "id", "invalid account id"); ok {
		values, err := h.Service.List(c.Request.Context(), id)
		errorMap{fallback: "Could not load the asset's values"}.answer(c, 200, values, err)
	}
}

// Save sets the value on a date. A missing value removes it.
func (h AssetValuations) Save(c *gin.Context) {
	var body struct {
		AsOf  string   `json:"asOf"`
		Value *float64 `json:"value"`
	}
	if id, ok := pathUUID(c, "id", "Invalid value"); ok && bindJSONAs(c, &body, "Invalid value") {
		err := h.Service.Save(c.Request.Context(), id, body.AsOf, body.Value)
		errorMap{cases: []errorCase{
			{service.ErrInvalidValuation, 400, ""},
			{repository.ErrAssetClosed, 409, ""},
			{repository.ErrNotFound, 404, "Only asset accounts have a value"},
		}, fallback: "Could not save the value"}.answer(c, 200, gin.H{"saved": true}, err)
	}
}
