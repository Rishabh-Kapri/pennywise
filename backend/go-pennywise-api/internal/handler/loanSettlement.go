package handler

import (
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h LoanLinks) Settle(c *gin.Context) {
	id, err := uuid.Parse(c.Param("accountId"))
	var settlement model.LoanSettlement
	if err != nil || c.ShouldBindJSON(&settlement) != nil {
		c.JSON(400, gin.H{"error": "Invalid settlement"})
		return
	}
	settlement.AccountID = id
	err = h.Service.Settle(c.Request.Context(), settlement)
	switch {
	case errors.Is(err, service.ErrInvalidSettlement):
		c.JSON(400, gin.H{"error": err.Error()})
	case errors.Is(err, repository.ErrAuditConflict):
		c.JSON(409, gin.H{"error": "Can't settle on this date. Check for payments after it, and pause any recurring payment to this loan."})
	case err != nil:
		c.JSON(500, gin.H{"error": "Could not settle the loan"})
	default:
		c.JSON(200, gin.H{"saved": true})
	}
}

func (h LoanLinks) Reopen(c *gin.Context) {
	id, err := uuid.Parse(c.Param("accountId"))
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid account ID"})
		return
	}
	err = h.Service.Reopen(c.Request.Context(), id)
	switch {
	case errors.Is(err, repository.ErrAuditConflict):
		c.JSON(409, gin.H{"error": "This loan can't be reopened, because a loan it shared payments with has been linked again since."})
	case err != nil:
		c.JSON(500, gin.H{"error": "Could not reopen the loan"})
	default:
		c.JSON(200, gin.H{"saved": true})
	}
}
