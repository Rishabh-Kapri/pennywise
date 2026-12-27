package handler

import (
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type ExpectedPayments struct{ Service service.ExpectedPayments }

// List returns every expected payment, or those of ?transactionId=.
func (h ExpectedPayments) List(c *gin.Context) {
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
	expectedAnswer(c, list, err)
}

func (h ExpectedPayments) Candidates(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		list, err := h.Service.Candidates(c.Request.Context(), id)
		expectedAnswer(c, list, err)
	}
}

func (h ExpectedPayments) Create(c *gin.Context) {
	var in model.ExpectedPaymentInput
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "Invalid expected payment"})
		return
	}
	id, err := h.Service.Create(c.Request.Context(), in)
	expectedAnswer(c, gin.H{"id": id}, err)
}

func (h ExpectedPayments) Update(c *gin.Context) {
	var in model.ExpectedPaymentInput
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "Invalid expected payment"})
		return
	}
	expectedAnswer(c, gin.H{"id": id}, h.Service.Update(c.Request.Context(), id, in))
}

func (h ExpectedPayments) Delete(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		expectedAnswer(c, gin.H{"id": id}, h.Service.Delete(c.Request.Context(), id))
	}
}

// Match links a posted credit. ?useCategory=true also moves the credit to the
// purchase's category, and &category= says which one when it was split.
func (h ExpectedPayments) Match(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if transaction, ok := pathID(c, "transactionId"); ok {
		var part *uuid.UUID
		if q := c.Query("category"); q != "" {
			category, err := uuid.Parse(q)
			if err != nil {
				c.JSON(400, gin.H{"error": "That isn't a category"})
				return
			}
			part = &category
		}
		expectedAnswer(c, gin.H{"id": id}, h.Service.Match(c.Request.Context(), id, transaction, c.Query("useCategory") == "true", part))
	}
}

// Refuse says a suggested credit isn't this one.
func (h ExpectedPayments) Refuse(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if transaction, ok := pathID(c, "transactionId"); ok {
		expectedAnswer(c, gin.H{"id": id}, h.Service.Refuse(c.Request.Context(), id, transaction))
	}
}

func (h ExpectedPayments) Unmatch(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if transaction, ok := pathID(c, "transactionId"); ok {
		expectedAnswer(c, gin.H{"id": id}, h.Service.Unmatch(c.Request.Context(), id, transaction))
	}
}

// Notices lists the refunds shops announced that wait for an answer.
func (h ExpectedPayments) Notices(c *gin.Context) {
	list, err := h.Service.Notices(c.Request.Context())
	expectedAnswer(c, list, err)
}

// AcceptNotice expects an announced refund, of {"transactionId"} or of nothing known.
func (h ExpectedPayments) AcceptNotice(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var in struct {
		TransactionID *uuid.UUID `json:"transactionId"`
	}
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "Invalid purchase"})
		return
	}
	expected, err := h.Service.AcceptNotice(c.Request.Context(), id, in.TransactionID)
	expectedAnswer(c, gin.H{"id": expected}, err)
}

func (h ExpectedPayments) DismissNotice(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		expectedAnswer(c, gin.H{"id": id}, h.Service.DismissNotice(c.Request.Context(), id))
	}
}

// pathID reads a uuid path parameter and answers 400 when it isn't one.
func pathID(c *gin.Context, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid id"})
	}
	return id, err == nil
}

func expectedAnswer(c *gin.Context, body any, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidExpected):
		c.JSON(400, gin.H{"error": err.Error()})
	case errors.Is(err, repository.ErrAuditConflict):
		c.JSON(409, gin.H{"error": "This transaction already settles another expected payment"})
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(404, gin.H{"error": "Not found. A refund needs a purchase it doesn't exceed, and a match needs money that came in."})
	case err != nil:
		_ = c.Error(err)
		c.JSON(500, gin.H{"error": "Could not update expected payments"})
	default:
		c.JSON(200, body)
	}
}
