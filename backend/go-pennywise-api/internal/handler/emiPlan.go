package handler

import (
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type EMIPlans struct{ Service service.EMIPlans }

// List returns every EMI, or the one ?transactionId= belongs to.
func (h EMIPlans) List(c *gin.Context) {
	var transaction *uuid.UUID
	if raw := c.Query("transactionId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			c.JSON(400, gin.H{"error": "invalid transaction id"})
			return
		}
		transaction = &id
	}
	list, err := h.Service.List(c.Request.Context(), transaction)
	emiAnswer(c, list, err)
}

func (h EMIPlans) Save(c *gin.Context) {
	var in model.EMIPlanInput
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "Invalid EMI"})
		return
	}
	emiAnswer(c, gin.H{"saved": true}, h.Service.Save(c.Request.Context(), in))
}

func (h EMIPlans) Delete(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		emiAnswer(c, gin.H{"saved": true}, h.Service.Delete(c.Request.Context(), id))
	}
}

// SetCredit confirms the conversion credit (PUT) or takes it back (DELETE).
func (h EMIPlans) SetCredit(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var credit *uuid.UUID
	if c.Request.Method == "PUT" {
		transaction, ok := pathID(c, "transactionId")
		if !ok {
			return
		}
		credit = &transaction
	}
	emiAnswer(c, gin.H{"saved": true}, h.Service.SetCredit(c.Request.Context(), id, credit, c.Query("useCategory") == "true"))
}

// SetInstalment links a debit (PUT) or says it isn't an instalment (DELETE).
func (h EMIPlans) SetInstalment(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if transaction, ok := pathID(c, "transactionId"); ok {
		emiAnswer(c, gin.H{"saved": true}, h.Service.SetInstalment(c.Request.Context(), id, transaction, c.Request.Method == "PUT"))
	}
}

func emiAnswer(c *gin.Context, body any, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidEMI):
		c.JSON(400, gin.H{"error": err.Error()})
	case errors.Is(err, repository.ErrAuditConflict):
		c.JSON(409, gin.H{"error": "This credit already belongs to another EMI"})
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(404, gin.H{"error": "Not found. An EMI needs a credit card purchase, and its credit must be on the same card."})
	case err != nil:
		_ = c.Error(err)
		c.JSON(500, gin.H{"error": "Could not update the EMI"})
	default:
		c.JSON(200, body)
	}
}
