package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type APIKeyHandler struct{ Service service.APIKeyService }

func (h APIKeyHandler) Create(c *gin.Context) {
	var body model.APIKey
	if bindJSONOr(c, &body, http.StatusInternalServerError) {
		key, err := h.Service.Create(c.Request.Context(), &body)
		answer(c, http.StatusCreated, key, err, http.StatusBadRequest)
	}
}

func (h APIKeyHandler) GetAll(c *gin.Context) {
	keys, err := h.Service.GetAll(c.Request.Context())
	answer(c, http.StatusOK, keys, err, http.StatusBadRequest)
}

func (h APIKeyHandler) GetByKeyID(c *gin.Context) {
	if keyID, ok := pathKeyID(c); ok {
		key, err := h.Service.GetByKeyID(c.Request.Context(), keyID)
		answer(c, http.StatusOK, key, err, http.StatusBadRequest)
	}
}

// Revoke handles DELETE /api/keys/:keyID: the key stops authenticating at once.
func (h APIKeyHandler) Revoke(c *gin.Context) {
	if keyID, ok := pathKeyID(c); ok {
		err := h.Service.Revoke(c.Request.Context(), keyID)
		errorMap{cases: []errorCase{{repository.ErrNotFound, http.StatusNotFound, "api key not found"}}}.
			answer(c, http.StatusNoContent, nil, err)
	}
}

func pathKeyID(c *gin.Context) (string, bool) {
	keyID := c.Param("keyID")
	if keyID == "" {
		refuse(c, http.StatusBadRequest, "keyID is required")
	}
	return keyID, keyID != ""
}
