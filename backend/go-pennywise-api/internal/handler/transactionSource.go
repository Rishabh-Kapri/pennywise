package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
)

type TransactionSourceHandler struct {
	Service *service.TransactionSourceService
}

// ListByTransaction is GET /transactions/:id/sources.
func (h TransactionSourceHandler) ListByTransaction(c *gin.Context) {
	if id, ok := bindTransactionID(c); ok {
		sources, err := h.Service.ListByTransaction(c.Request.Context(), id)
		answer(c, http.StatusOK, sources, err, http.StatusInternalServerError)
	}
}
