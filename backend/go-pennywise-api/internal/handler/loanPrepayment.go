package handler

import (
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h LoanLinks) Postings(c *gin.Context) {
	id, err := uuid.Parse(c.Param("accountId"))
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid account ID"})
		return
	}
	postings, err := h.Service.Postings(c.Request.Context(), id)
	if err != nil {
		c.JSON(500, gin.H{"error": "Could not load loan payments"})
		return
	}
	c.JSON(200, postings)
}

func (h LoanLinks) Quote(c *gin.Context) {
	id, err := uuid.Parse(c.Param("accountId"))
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid account ID"})
		return
	}
	quote, err := h.Service.Quote(c.Request.Context(), id, c.Query("on"))
	switch {
	case errors.Is(err, service.ErrInvalidPrepayment):
		c.JSON(400, gin.H{"error": "Choose a loan and a valid date"})
	case err != nil:
		c.JSON(500, gin.H{"error": "Could not calculate the loan balance"})
	default:
		c.JSON(200, quote)
	}
}

func (h LoanLinks) SavePrepayment(c *gin.Context) {
	account, err := uuid.Parse(c.Param("accountId"))
	payment, paymentErr := uuid.Parse(c.Param("paymentId"))
	var p model.LoanPrepayment
	if err != nil || paymentErr != nil || c.ShouldBindJSON(&p) != nil {
		c.JSON(400, gin.H{"error": "Invalid prepayment"})
		return
	}
	p.AccountID, p.PaymentID = account, payment
	err = h.Service.SavePrepayment(c.Request.Context(), p)
	switch {
	case errors.Is(err, service.ErrInvalidPrepayment):
		c.JSON(400, gin.H{"error": err.Error()})
	case errors.Is(err, repository.ErrAuditConflict):
		c.JSON(409, gin.H{"error": "Refresh, then check the payment, its amount and the new EMI's date."})
	case err != nil:
		c.JSON(500, gin.H{"error": "Could not save the prepayment"})
	default:
		c.JSON(200, gin.H{"saved": true})
	}
}

func (h LoanLinks) RemovePrepayment(c *gin.Context) {
	account, err := uuid.Parse(c.Param("accountId"))
	payment, paymentErr := uuid.Parse(c.Param("paymentId"))
	if err != nil || paymentErr != nil {
		c.JSON(400, gin.H{"error": "Invalid prepayment"})
		return
	}
	err = h.Service.RemovePrepayment(c.Request.Context(), account, payment)
	switch {
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(404, gin.H{"error": "This payment isn't marked as a prepayment."})
	case err != nil:
		c.JSON(500, gin.H{"error": "Could not remove the prepayment"})
	default:
		c.JSON(200, gin.H{"saved": true})
	}
}
