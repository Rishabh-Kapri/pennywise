package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
)

// EmailedReceiptHandler serves /api/emailed-receipts: receipts that came by
// email and wait for their payment.
type EmailedReceiptHandler struct{ Receipts service.EmailedReceipts }

func (h EmailedReceiptHandler) List(c *gin.Context) {
	list, err := h.Receipts.List(c.Request.Context())
	h.respond(c, list, err)
}

// Attach is POST /:id/attach with the payment's transactionId.
func (h EmailedReceiptHandler) Attach(c *gin.Context) {
	id, ok := pathUUID(c, "id", "Error while parsing id")
	if !ok {
		return
	}
	var body struct {
		TransactionID uuid.UUID `json:"transactionId"`
	}
	if c.ShouldBindJSON(&body) != nil || body.TransactionID == uuid.Nil {
		refuse(c, http.StatusBadRequest, "Choose the payment this receipt is for.")
		return
	}
	h.respond(c, gin.H{"id": id}, h.Receipts.Attach(c.Request.Context(), id, body.TransactionID))
}

func (h EmailedReceiptHandler) Dismiss(c *gin.Context) {
	id, ok := pathUUID(c, "id", "Error while parsing id")
	if !ok {
		return
	}
	h.respond(c, gin.H{"id": id}, h.Receipts.Dismiss(c.Request.Context(), id))
}

func (h EmailedReceiptHandler) respond(c *gin.Context, body any, err error) {
	var e *errs.Error
	switch {
	case err == nil:
		c.JSON(http.StatusOK, body)
	case errors.As(err, &e) && e.Code == errs.CodeInvalidArgument:
		refuse(c, http.StatusConflict, e.Message)
	default:
		logger.Logger(c.Request.Context()).Error("emailed receipt request failed", "error", err)
		refuse(c, http.StatusInternalServerError, "Couldn't do that right now. Try again.")
	}
}
