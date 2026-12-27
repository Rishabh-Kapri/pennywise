package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type ReceiptHandler struct{ Receipts service.Receipts }

// Read starts reading a transaction's receipts.
func (h ReceiptHandler) Read(c *gin.Context) { h.respond(c, http.StatusAccepted, h.Receipts.Read) }

// View returns what was read, as a suggested split.
func (h ReceiptHandler) View(c *gin.Context) { h.respond(c, http.StatusOK, h.Receipts.View) }

// Place files one of the receipt's items in another category.
func (h ReceiptHandler) Place(c *gin.Context) {
	line, err := strconv.Atoi(c.Param("line"))
	var body struct {
		Name       string    `json:"name"`
		CategoryID uuid.UUID `json:"categoryId"`
	}
	if err != nil || c.ShouldBindJSON(&body) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Choose a category for the item."})
		return
	}
	h.respond(c, http.StatusOK, func(ctx context.Context, id uuid.UUID) (model.ReceiptView, error) {
		return h.Receipts.Place(ctx, id, line, body.Name, body.CategoryID)
	})
}

func (h ReceiptHandler) respond(c *gin.Context, status int, run func(context.Context, uuid.UUID) (model.ReceiptView, error)) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Error while parsing id"})
		return
	}
	view, err := run(c.Request.Context(), id)
	var e *errs.Error
	switch {
	case err == nil:
		c.JSON(status, view)
	case errors.As(err, &e) && e.Code == errs.CodeInvalidArgument:
		c.JSON(http.StatusBadRequest, gin.H{"error": e.Message})
	case errs.HasCode(err, errs.CodeTransactionLookupFailed):
		c.JSON(http.StatusNotFound, gin.H{"error": "transaction not found"})
	default:
		logger.Logger(c.Request.Context()).Error("receipt request failed", "transactionId", id, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Couldn't read receipts right now. Try again."})
	}
}

// File is where cipher gets the documents of a reading it is doing.
func (h ReceiptHandler) File(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	document, docErr := uuid.Parse(c.Param("docId"))
	if err != nil || docErr != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Error while parsing id"})
		return
	}
	doc, reader, err := h.Receipts.File(c.Request.Context(), id, document)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
		return
	}
	defer reader.Close()
	c.Header("Cache-Control", "private, no-store")
	c.DataFromReader(http.StatusOK, doc.SizeBytes, doc.MimeType, reader, nil)
}
