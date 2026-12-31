package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type AIProviderHandler struct{ Service *service.AIProviderService }

var aiProviderErrors = errorMap{cases: []errorCase{
	{service.ErrInvalidAIProvider, http.StatusBadRequest, ""},
	{service.ErrAIProviderKeyRequired, http.StatusBadRequest, ""},
	{service.ErrAIProviderReadOnly, http.StatusForbidden, ""},
	{repository.ErrLLMProviderNotFound, http.StatusNotFound, ""},
	{service.ErrAIProvidersDisabled, http.StatusServiceUnavailable, ""},
}}

func (h AIProviderHandler) List(c *gin.Context) {
	if userID, ok := currentUser(c); ok {
		providers, err := h.Service.List(c.Request.Context(), userID)
		answer(c, http.StatusOK, providers, err, http.StatusInternalServerError)
	}
}

func (h AIProviderHandler) Upsert(c *gin.Context) {
	var body model.UpsertUserLLMProviderRequest
	if userID, ok := currentUser(c); ok && bindJSON(c, &body) {
		provider, err := h.Service.Upsert(c.Request.Context(), userID, model.LLMProviderName(c.Param("provider")), body)
		aiProviderErrors.answer(c, http.StatusOK, provider, err)
	}
}

func (h AIProviderHandler) SetPrivacy(c *gin.Context) {
	var body model.SetUserLLMModelPrivacyRequest
	if userID, ok := currentUser(c); ok && bindJSON(c, &body) {
		provider, err := h.Service.SetPrivacy(c.Request.Context(), userID, model.LLMProviderName(c.Param("provider")), body.Privacy)
		aiProviderErrors.answer(c, http.StatusOK, provider, err)
	}
}

func (h AIProviderHandler) Delete(c *gin.Context) {
	if userID, ok := currentUser(c); ok {
		err := h.Service.Delete(c.Request.Context(), userID, model.LLMProviderName(c.Param("provider")))
		aiProviderErrors.answer(c, http.StatusNoContent, nil, err)
	}
}
