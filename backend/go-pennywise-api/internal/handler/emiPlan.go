package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type EMIPlans struct{ Service service.EMIPlans }

var emiErrors = errorMap{cases: []errorCase{
	{service.ErrInvalidEMI, 400, ""},
	{repository.ErrAuditConflict, 409, "This credit already belongs to another EMI"},
	{repository.ErrNotFound, 404, "Not found. An EMI needs a credit card purchase, and its credit must be on the same card."},
}, fallback: "Could not update the EMI", logOther: true}

// List returns every EMI, or the one ?transactionId= belongs to.
func (h EMIPlans) List(c *gin.Context) {
	if transaction, ok := queryUUID(c, "transactionId", "invalid transaction id"); ok {
		list, err := h.Service.List(c.Request.Context(), transaction)
		emiErrors.answer(c, 200, list, err)
	}
}

func (h EMIPlans) Save(c *gin.Context) {
	var in model.EMIPlanInput
	if bindJSONAs(c, &in, "Invalid EMI") {
		emiErrors.answer(c, 200, gin.H{"saved": true}, h.Service.Save(c.Request.Context(), in))
	}
}

func (h EMIPlans) Delete(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		emiErrors.answer(c, 200, gin.H{"saved": true}, h.Service.Delete(c.Request.Context(), id))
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
	err := h.Service.SetCredit(c.Request.Context(), id, credit, c.Query("useCategory") == "true")
	emiErrors.answer(c, 200, gin.H{"saved": true}, err)
}

// SetInstalment links a debit (PUT) or says it isn't an instalment (DELETE).
func (h EMIPlans) SetInstalment(c *gin.Context) {
	if id, transaction, ok := idAndTransaction(c); ok {
		err := h.Service.SetInstalment(c.Request.Context(), id, transaction, c.Request.Method == "PUT")
		emiErrors.answer(c, 200, gin.H{"saved": true}, err)
	}
}

// idAndTransaction reads the :id and :transactionId of a match route.
func idAndTransaction(c *gin.Context) (id, transaction uuid.UUID, ok bool) {
	if id, ok = pathID(c, "id"); ok {
		transaction, ok = pathID(c, "transactionId")
	}
	return id, transaction, ok
}
