package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ReceiptUploadHandler serves /api/receipts: bills added on their own.
type ReceiptUploadHandler struct {
	Intake  service.ReceiptIntake
	Answers service.ReceiptAnswers
	Inbox   service.ReceiptInbox
}

// Add is POST /api/receipts: multipart accountId and the bill's `pages`, in order.
func (h ReceiptUploadHandler) Add(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxScanTotalBytes)
	form, err := c.MultipartForm()
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			refuse(c, http.StatusRequestEntityTooLarge, fmt.Sprintf("A bill can be up to %d MB.", service.MaxScanTotalBytes>>20))
			return
		}
		refuse(c, http.StatusBadRequest, "Choose a photo or PDF of the bill.")
		return
	}
	defer func() { _ = form.RemoveAll() }()
	account, err := uuid.Parse(c.PostForm("accountId"))
	if err != nil {
		refuse(c, http.StatusBadRequest, "Choose the account you paid from.")
		return
	}
	headers := form.File["pages"]
	if len(headers) > service.MaxReceiptPages {
		refuse(c, http.StatusBadRequest, fmt.Sprintf("A bill can have up to %d pages.", service.MaxReceiptPages))
		return
	}
	files := make([]service.ScanPage, 0, len(headers))
	for _, header := range headers {
		data, err := readPart(header)
		if err != nil {
			refuse(c, http.StatusBadRequest, "One of the files couldn't be read. Add them again.")
			return
		}
		files = append(files, service.ScanPage{Name: header.Filename, Data: data})
	}
	view, err := h.Intake.Add(c.Request.Context(), account, files)
	h.respond(c, http.StatusAccepted, view, err)
}

// List is GET /api/receipts.
func (h ReceiptUploadHandler) List(c *gin.Context) {
	views, err := h.Inbox.List(c.Request.Context())
	h.respond(c, http.StatusOK, views, err)
}

// Finish is POST /api/receipts/:id/finish with a service.ReceiptFinish.
func (h ReceiptUploadHandler) Finish(c *gin.Context) {
	var in service.ReceiptFinish
	if !bindJSONAs(c, &in, "invalid body") {
		return
	}
	h.one(c, func(ctx context.Context, id uuid.UUID) (model.ReceiptUploadView, error) {
		return h.Answers.Finish(ctx, id, in)
	})
}

// Separate is POST /api/receipts/:id/separate.
func (h ReceiptUploadHandler) Separate(c *gin.Context) { h.one(c, h.Answers.Separate) }

// Again is POST /api/receipts/:id/read.
func (h ReceiptUploadHandler) Again(c *gin.Context) { h.one(c, h.Intake.Again) }

// Clear is DELETE /api/receipts/:id.
func (h ReceiptUploadHandler) Clear(c *gin.Context) {
	h.one(c, func(ctx context.Context, id uuid.UUID) (model.ReceiptUploadView, error) {
		return model.ReceiptUploadView{ID: id}, h.Inbox.Clear(ctx, id)
	})
}

// File is GET /api/receipts/:id/file.
func (h ReceiptUploadHandler) File(c *gin.Context) {
	id, ok := pathUUID(c, "id", "Error while parsing id")
	if !ok {
		return
	}
	upload, reader, err := h.Inbox.File(c.Request.Context(), id)
	if err != nil {
		refuse(c, http.StatusNotFound, "bill not found")
		return
	}
	defer reader.Close()
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.DataFromReader(http.StatusOK, upload.SizeBytes, upload.MimeType, reader, nil)
}

func (h ReceiptUploadHandler) one(c *gin.Context, run func(context.Context, uuid.UUID) (model.ReceiptUploadView, error)) {
	id, ok := pathUUID(c, "id", "Error while parsing id")
	if !ok {
		return
	}
	view, err := run(c.Request.Context(), id)
	h.respond(c, http.StatusOK, view, err)
}

// respond passes on only errors written for the user.
func (h ReceiptUploadHandler) respond(c *gin.Context, status int, body any, err error) {
	var e *errs.Error
	switch {
	case err == nil:
		c.JSON(status, body)
	case errors.Is(err, repository.ErrNotFound):
		refuse(c, http.StatusNotFound, "That bill isn't there any more.")
	case errors.As(err, &e) && e.Code == errs.CodeInvalidArgument:
		refuse(c, http.StatusBadRequest, e.Message)
	case errors.As(err, &e) && e.Code == errs.CodeJobInvalidState:
		refuse(c, http.StatusConflict, e.Message)
	default:
		logger.Logger(c.Request.Context()).Error("bill request failed", "error", err)
		refuse(c, http.StatusInternalServerError, "Couldn't do that right now. Try again.")
	}
}
