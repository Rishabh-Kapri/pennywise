package handler

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

type Bills struct {
	Service service.Bills
	// EmailFile downloads a file attached to an email.
	EmailFile func(context.Context, model.MailFileRequest) ([]byte, error)
}

// File gives cipher a bill's PDF from the email it came with. Nobody else may
// ask: the email is one member's.
func (h Bills) File(c *gin.Context) {
	if !utils.VerifiedInternalFromContext(c.Request.Context()) {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	var in model.MailFileRequest
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid file"})
		return
	}
	data, err := h.EmailFile(c.Request.Context(), in)
	if err != nil {
		_ = c.Error(err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "Could not download the file"})
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Data(http.StatusOK, "application/octet-stream", data)
}

var billErrors = errorMap{cases: []errorCase{
	{service.ErrInvalidBill, 400, ""},
	{repository.ErrAuditConflict, 409, "This payment already settles another bill"},
	{repository.ErrNotFound, 404, "That bill or payment is no longer there"},
}, fallback: "Could not update bills", logOther: true}

func (h Bills) List(c *gin.Context) {
	list, err := h.Service.List(c.Request.Context())
	billErrors.answer(c, 200, list, err)
}

func (h Bills) Create(c *gin.Context) { h.save(c, uuid.New(), true) }

func (h Bills) Update(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		h.save(c, id, false)
	}
}

func (h Bills) save(c *gin.Context, id uuid.UUID, create bool) {
	var in model.BillInput
	if bindJSONAs(c, &in, "Invalid bill") {
		billErrors.answer(c, 200, gin.H{"id": id}, h.Service.Save(c.Request.Context(), id, in, create))
	}
}

func (h Bills) Candidates(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		list, err := h.Service.Candidates(c.Request.Context(), id)
		billErrors.answer(c, 200, list, err)
	}
}

func (h Bills) Match(c *gin.Context) {
	if id, transaction, ok := idAndTransaction(c); ok {
		billErrors.answer(c, 200, gin.H{"id": id}, h.Service.Pay(c.Request.Context(), id, &transaction))
	}
}

func (h Bills) Unmatch(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		billErrors.answer(c, 200, gin.H{"id": id}, h.Service.Pay(c.Request.Context(), id, nil))
	}
}

func (h Bills) CardDues(c *gin.Context) {
	list, err := h.Service.CardDues(c.Request.Context())
	billErrors.answer(c, 200, list, err)
}

// ConfirmCardDue marks a card statement settled (PUT) or not (DELETE).
func (h Bills) ConfirmCardDue(c *gin.Context) {
	statement, ok := pathID(c, "id")
	if !ok {
		return
	}
	if account, ok := pathID(c, "accountId"); ok {
		err := h.Service.ConfirmCardDue(c.Request.Context(), statement, account, c.Request.Method == "PUT")
		billErrors.answer(c, 200, gin.H{"saved": true}, err)
	}
}

// Suggestions lists payees that are paid monthly and that nothing tracks.
func (h Bills) Suggestions(c *gin.Context) {
	list, err := h.Service.Suggestions(c.Request.Context())
	billErrors.answer(c, 200, list, err)
}

func (h Bills) DismissSuggestion(c *gin.Context) {
	if payee, ok := pathID(c, "payeeId"); ok {
		billErrors.answer(c, 200, gin.H{"dismissed": true}, h.Service.DismissSuggestion(c.Request.Context(), payee))
	}
}
