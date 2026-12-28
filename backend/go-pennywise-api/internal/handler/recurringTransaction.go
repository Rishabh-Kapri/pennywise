package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type RecurringTransactionHandler struct {
	Service *service.RecurringTransactionService
}

func (h RecurringTransactionHandler) List(c *gin.Context) {
	rules, err := h.Service.GetAll(c.Request.Context())
	answer(c, http.StatusOK, rules, err, http.StatusInternalServerError)
}

func (h RecurringTransactionHandler) Create(c *gin.Context) {
	var body model.RecurringTransaction
	if !bindJSON(c, &body) {
		return
	}
	created, err := h.Service.Create(c.Request.Context(), body)
	answer(c, http.StatusCreated, created, err, http.StatusBadRequest)
}

func (h RecurringTransactionHandler) Update(c *gin.Context) {
	var body model.RecurringTransaction
	id, ok := pathID(c, "id")
	if !ok || !bindJSON(c, &body) {
		return
	}
	updated, err := h.Service.Update(c.Request.Context(), id, body)
	if errors.Is(err, repository.ErrNotFound) {
		refuse(c, http.StatusNotFound, "recurring transaction not found")
		return
	}
	answer(c, http.StatusOK, updated, err, http.StatusBadRequest)
}

func (h RecurringTransactionHandler) DeleteById(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	err := h.Service.DeleteById(c.Request.Context(), id)
	if errors.Is(err, repository.ErrNotFound) {
		refuse(c, http.StatusNotFound, "recurring transaction not found")
		return
	}
	answer(c, http.StatusOK, gin.H{"message": "recurring transaction deleted"}, err, http.StatusInternalServerError)
}

// Run materializes everything currently due for this budget, so the user
// doesn't have to wait for the next scheduler tick.
func (h RecurringTransactionHandler) Run(c *gin.Context) {
	result, err := h.Service.RunDue(c.Request.Context())
	answer(c, http.StatusOK, result, err, http.StatusInternalServerError)
}
