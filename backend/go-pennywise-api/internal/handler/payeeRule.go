package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type payeeRules interface {
	GetAllRules(ctx context.Context) ([]model.PayeeRuleDetails, error)
	GetRules(ctx context.Context, payeeID uuid.UUID) ([]model.PayeeRuleDetails, error)
	CreateRule(ctx context.Context, payeeID uuid.UUID, rule model.PayeeRule) error
	UpdateRule(ctx context.Context, payeeID, ruleID uuid.UUID, rule model.PayeeRule) error
	DeleteRule(ctx context.Context, ruleID uuid.UUID) error
}

type PayeeRuleHandler struct{ Service payeeRules }

func (h PayeeRuleHandler) GetRules(c *gin.Context) {
	id, ok := pathUUID(c, "id", "Error while parsing id")
	if !ok {
		return
	}
	rules, err := h.Service.GetRules(c.Request.Context(), id)
	errorMap{fallback: "Error while getting payee rules"}.answer(c, http.StatusOK, rules, err)
}

func (h PayeeRuleHandler) CreateRule(c *gin.Context) {
	var body model.PayeeRule
	id, ok := pathUUID(c, "id", "Error while parsing id")
	if !ok || !bindJSON(c, &body) {
		return
	}
	err := h.Service.CreateRule(c.Request.Context(), id, body)
	switch {
	case errors.Is(err, service.ErrPayeeNotFound), errors.Is(err, service.ErrPayeeInUse):
		payeeErrors.write(c, err)
	default:
		answer(c, http.StatusCreated, gin.H{"message": "Payee rule created"}, err, http.StatusBadRequest)
	}
}

func (h PayeeRuleHandler) UpdateRule(c *gin.Context) {
	id, ok := pathUUID(c, "id", "Error while parsing id")
	if !ok {
		return
	}
	var body model.PayeeRule
	ruleID, ok := pathUUID(c, "ruleId", "Error while parsing rule id")
	if !ok || !bindJSON(c, &body) {
		return
	}
	err := h.Service.UpdateRule(c.Request.Context(), id, ruleID, body)
	if errors.Is(err, repository.ErrNotFound) {
		refuse(c, http.StatusNotFound, "This rule was deleted or moved, so your change wasn't saved")
		return
	}
	if errors.Is(err, repository.ErrDuplicate) {
		refuse(c, http.StatusConflict, "Another rule already uses this bank string")
		return
	}
	payeeErrors.answer(c, http.StatusOK, gin.H{"message": "Payee rule updated"}, err)
}

func (h PayeeRuleHandler) DeleteRule(c *gin.Context) {
	ruleID, ok := pathUUID(c, "ruleId", "Error while parsing rule id")
	if !ok {
		return
	}
	err := h.Service.DeleteRule(c.Request.Context(), ruleID)
	answer(c, http.StatusOK, gin.H{"message": "Payee rule deleted"}, err, http.StatusInternalServerError)
}

func (h PayeeRuleHandler) ListRules(c *gin.Context) {
	rules, err := h.Service.GetAllRules(c.Request.Context())
	answer(c, http.StatusOK, rules, err, http.StatusInternalServerError)
}
