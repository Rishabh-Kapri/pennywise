package handler

import (
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Bills struct{ Service service.Bills }

func (h Bills) List(c *gin.Context) {
	list, err := h.Service.List(c.Request.Context())
	billAnswer(c, list, err)
}

func (h Bills) Create(c *gin.Context) { h.save(c, uuid.New(), true) }

func (h Bills) Update(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		h.save(c, id, false)
	}
}

func (h Bills) save(c *gin.Context, id uuid.UUID, create bool) {
	var in model.BillInput
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "Invalid bill"})
		return
	}
	billAnswer(c, gin.H{"id": id}, h.Service.Save(c.Request.Context(), id, in, create))
}

func (h Bills) Candidates(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		list, err := h.Service.Candidates(c.Request.Context(), id)
		billAnswer(c, list, err)
	}
}

func (h Bills) Match(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if transaction, ok := pathID(c, "transactionId"); ok {
		billAnswer(c, gin.H{"id": id}, h.Service.Pay(c.Request.Context(), id, &transaction))
	}
}

func (h Bills) Unmatch(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		billAnswer(c, gin.H{"id": id}, h.Service.Pay(c.Request.Context(), id, nil))
	}
}

func (h Bills) CardDues(c *gin.Context) {
	list, err := h.Service.CardDues(c.Request.Context())
	billAnswer(c, list, err)
}

// ConfirmCardDue marks a card statement settled (PUT) or not (DELETE).
func (h Bills) ConfirmCardDue(c *gin.Context) {
	statement, ok := pathID(c, "id")
	if !ok {
		return
	}
	if account, ok := pathID(c, "accountId"); ok {
		billAnswer(c, gin.H{"saved": true}, h.Service.ConfirmCardDue(c.Request.Context(), statement, account, c.Request.Method == "PUT"))
	}
}

// Suggestions lists payees that are paid monthly and that nothing tracks.
func (h Bills) Suggestions(c *gin.Context) {
	list, err := h.Service.Suggestions(c.Request.Context())
	billAnswer(c, list, err)
}

func (h Bills) DismissSuggestion(c *gin.Context) {
	if payee, ok := pathID(c, "payeeId"); ok {
		billAnswer(c, gin.H{"dismissed": true}, h.Service.DismissSuggestion(c.Request.Context(), payee))
	}
}

func billAnswer(c *gin.Context, body any, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidBill):
		c.JSON(400, gin.H{"error": err.Error()})
	case errors.Is(err, repository.ErrAuditConflict):
		c.JSON(409, gin.H{"error": "This payment already settles another bill"})
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(404, gin.H{"error": "That bill or payment is no longer there"})
	case err != nil:
		_ = c.Error(err)
		c.JSON(500, gin.H{"error": "Could not update bills"})
	default:
		c.JSON(200, body)
	}
}
