package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// AIModelHandler serves /api/ai-models: the models a user runs with their
// saved keys.
type AIModelHandler struct {
	Service *service.AIModelService
	Picker  service.AIModelPicker
}

func aiModelErrorStatus(err error) int {
	switch {
	case errors.Is(err, service.ErrInvalidAIModel), errors.Is(err, service.ErrInvalidAIProvider):
		return http.StatusBadRequest
	case errors.Is(err, service.ErrAIModelTestFailed):
		return http.StatusUnprocessableEntity
	case errors.Is(err, service.ErrAIModelListFailed):
		return http.StatusBadGateway
	case errors.Is(err, service.ErrAIProviderReadOnly):
		return http.StatusForbidden
	case errors.Is(err, repository.ErrLLMModelNotFound), errors.Is(err, repository.ErrLLMProviderNotFound):
		return http.StatusNotFound
	case errors.Is(err, repository.ErrLLMModelExists):
		return http.StatusConflict
	}
	return http.StatusInternalServerError
}

// userAndID reads the user and the :id param, writing the error response
// itself when either is missing.
func userAndID(c *gin.Context) (userID, id uuid.UUID, ok bool) {
	if userID, ok = currentUser(c); ok {
		id, ok = pathUUID(c, "id", "invalid model id")
	}
	return userID, id, ok
}

func (h AIModelHandler) List(c *gin.Context) {
	if userID, ok := currentUser(c); ok {
		models, err := h.Service.List(c.Request.Context(), userID)
		answer(c, http.StatusOK, models, err, http.StatusInternalServerError)
	}
}

func (h AIModelHandler) Create(c *gin.Context) {
	var body model.CreateUserLLMModelRequest
	if userID, ok := currentUser(c); ok && bindJSON(c, &body) {
		m, err := h.Service.Create(c.Request.Context(), userID, body)
		answer(c, http.StatusCreated, m, err, aiModelErrorStatus(err))
	}
}

func (h AIModelHandler) Update(c *gin.Context) {
	var body model.UpdateUserLLMModelRequest
	if userID, id, ok := userAndID(c); ok && bindJSON(c, &body) {
		m, err := h.Service.Update(c.Request.Context(), userID, id, body)
		answer(c, http.StatusOK, m, err, aiModelErrorStatus(err))
	}
}

func (h AIModelHandler) SetDefault(c *gin.Context) {
	if userID, id, ok := userAndID(c); ok {
		m, err := h.Service.SetDefault(c.Request.Context(), userID, id)
		answer(c, http.StatusOK, m, err, aiModelErrorStatus(err))
	}
}

func (h AIModelHandler) SetEnabled(c *gin.Context) {
	var body model.SetUserLLMModelEnabledRequest
	if userID, id, ok := userAndID(c); ok && bindJSON(c, &body) {
		m, err := h.Service.SetEnabled(c.Request.Context(), userID, id, *body.Enabled)
		answer(c, http.StatusOK, m, err, aiModelErrorStatus(err))
	}
}

// SetPricing replaces the model's prices; an omitted price is cleared. Its
// past calls without a provider cost are repriced in the same request.
func (h AIModelHandler) SetPricing(c *gin.Context) {
	var body model.SetUserLLMModelPricingRequest
	if userID, id, ok := userAndID(c); ok && bindJSON(c, &body) {
		m, err := h.Service.SetPricing(c.Request.Context(), userID, id, body)
		answer(c, http.StatusOK, m, err, aiModelErrorStatus(err))
	}
}

// Listed is GET /ai-providers/:provider/models: what the provider offers.
func (h AIModelHandler) Listed(c *gin.Context) {
	if userID, ok := currentUser(c); ok {
		models, err := h.Picker.List(c.Request.Context(), userID, model.LLMProviderName(c.Param("provider")))
		answer(c, http.StatusOK, models, err, aiModelErrorStatus(err))
	}
}

// AddListed saves models picked from that list.
func (h AIModelHandler) AddListed(c *gin.Context) {
	var body model.AddListedModelsRequest
	if userID, ok := currentUser(c); ok && bindJSON(c, &body) {
		models, err := h.Picker.Add(c.Request.Context(), userID, body)
		answer(c, http.StatusCreated, models, err, aiModelErrorStatus(err))
	}
}

// SetLimits replaces the model's token limits; an omitted one is removed.
func (h AIModelHandler) SetLimits(c *gin.Context) {
	var body model.SetUserLLMModelLimitsRequest
	if userID, id, ok := userAndID(c); ok && bindJSON(c, &body) {
		m, err := h.Service.SetLimits(c.Request.Context(), userID, id, body)
		answer(c, http.StatusOK, m, err, aiModelErrorStatus(err))
	}
}

// SetPrivacy replaces what the model may be sent for each task.
func (h AIModelHandler) SetPrivacy(c *gin.Context) {
	var body model.SetUserLLMModelPrivacyRequest
	if userID, id, ok := userAndID(c); ok && bindJSON(c, &body) {
		m, err := h.Service.SetPrivacy(c.Request.Context(), userID, id, body.Privacy)
		answer(c, http.StatusOK, m, err, aiModelErrorStatus(err))
	}
}

func (h AIModelHandler) Reorder(c *gin.Context) {
	var body model.ReorderUserLLMModelsRequest
	if userID, ok := currentUser(c); ok && bindJSON(c, &body) {
		err := h.Service.Reorder(c.Request.Context(), userID, body)
		answer(c, http.StatusNoContent, nil, err, aiModelErrorStatus(err))
	}
}

func (h AIModelHandler) Delete(c *gin.Context) {
	if userID, id, ok := userAndID(c); ok {
		err := h.Service.Delete(c.Request.Context(), userID, id)
		answer(c, http.StatusNoContent, nil, err, aiModelErrorStatus(err))
	}
}

func (h AIModelHandler) Test(c *gin.Context) {
	if userID, id, ok := userAndID(c); ok {
		res, err := h.Service.Test(c.Request.Context(), userID, id)
		status := aiModelErrorStatus(err)
		if status == http.StatusInternalServerError {
			status = http.StatusBadGateway
		}
		answer(c, http.StatusOK, res, err, status)
	}
}
