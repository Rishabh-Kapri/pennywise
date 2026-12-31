package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/userllm"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/gin-gonic/gin"
)

type LLMProviderHandler struct {
	resolver *userllm.Resolver
}

func NewLLMProviderHandler(resolver *userllm.Resolver) *LLMProviderHandler {
	return &LLMProviderHandler{resolver: resolver}
}

// TestModel makes a tiny call to a model with the budget owner's saved key. A
// failing model is a 200 with ok=false; only a missing key or bad input is an
// error.
func (h *LLMProviderHandler) TestModel(c *gin.Context) {
	var body sharedModel.TestUserLLMModelRequest
	if !bind(c, &body) {
		return
	}
	body.Slug = strings.TrimSpace(body.Slug)
	if !body.Provider.Valid() || !body.Kind.Valid() || body.Slug == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "a valid provider, kind and model are required"})
		return
	}
	res, err := h.resolver.Test(llmusage.WithPurpose(c.Request.Context(), sharedModel.LLMPurposeModelTest), body)
	if errors.Is(err, repository.ErrLLMProviderNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// ListModels returns the chat models a provider offers the budget owner's key.
func (h *LLMProviderHandler) ListModels(c *gin.Context) {
	models, err := h.resolver.ListModels(c.Request.Context(), sharedModel.LLMProviderName(c.Param("provider")))
	switch {
	case errors.Is(err, repository.ErrLLMProviderNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusOK, models)
	}
}
