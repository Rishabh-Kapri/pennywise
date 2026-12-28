package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type OnboardingHandler struct{ Service *service.OnboardingService }

func (h OnboardingHandler) Get(c *gin.Context) {
	onboarding, err := h.Service.Get(c.Request.Context())
	answer(c, http.StatusOK, onboarding, err, http.StatusInternalServerError)
}

func (h OnboardingHandler) Update(c *gin.Context) {
	var body model.UpdateBudgetOnboardingRequest
	if bindJSON(c, &body) {
		onboarding, err := h.Service.Update(c.Request.Context(), body)
		errorMap{cases: []errorCase{{service.ErrInvalidOnboardingStep, http.StatusBadRequest, ""}}}.
			answer(c, http.StatusOK, onboarding, err)
	}
}

func (h OnboardingHandler) BackfillEmails(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}
	var body model.OnboardingEmailBackfillRequest
	// The body is optional: no body means the default window.
	if c.Request.ContentLength > 0 && !bindJSON(c, &body) {
		return
	}
	res, err := h.Service.BackfillEmails(c.Request.Context(), userID, body.Days)
	switch {
	case errors.Is(err, service.ErrNoAIProvider):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error(), "code": "ai_provider_required"})
	case errors.Is(err, service.ErrNoGmailConnected):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error(), "code": "gmail_not_connected"})
	default:
		answer(c, http.StatusAccepted, res, err, http.StatusBadGateway)
	}
}
