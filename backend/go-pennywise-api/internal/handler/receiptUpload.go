package handler

import (
	"context"
	"errors"
	"fmt"
	"io"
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
type ReceiptUploadHandler struct{ Uploads service.ReceiptUploads }

// Add is POST /api/receipts: multipart accountId and the bill's `pages`, in order.
func (h ReceiptUploadHandler) Add(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxScanTotalBytes)
	form, err := c.MultipartForm()
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": fmt.Sprintf("A bill can be up to %d MB.", service.MaxScanTotalBytes>>20)})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "Choose a photo or PDF of the bill."})
		return
	}
	defer func() { _ = form.RemoveAll() }()
	account, err := uuid.Parse(c.PostForm("accountId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Choose the account you paid from."})
		return
	}
	headers := form.File["pages"]
	if len(headers) > service.MaxReceiptPages {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("A bill can have up to %d pages.", service.MaxReceiptPages)})
		return
	}
	files := make([]service.ScanPage, 0, len(headers))
	for _, header := range headers {
		file, err := header.Open()
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "One of the files couldn't be read. Add them again."})
			return
		}
		data, err := io.ReadAll(file)
		file.Close()
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "One of the files couldn't be read. Add them again."})
			return
		}
		files = append(files, service.ScanPage{Name: header.Filename, Data: data})
	}
	view, err := h.Uploads.Add(c.Request.Context(), account, files)
	h.respond(c, http.StatusAccepted, view, err)
}

// List is GET /api/receipts.
func (h ReceiptUploadHandler) List(c *gin.Context) {
	views, err := h.Uploads.List(c.Request.Context())
	h.respond(c, http.StatusOK, views, err)
}

// Finish is POST /api/receipts/:id/finish with a service.ReceiptFinish.
func (h ReceiptUploadHandler) Finish(c *gin.Context) {
	var in service.ReceiptFinish
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	h.one(c, func(ctx context.Context, id uuid.UUID) (model.ReceiptUploadView, error) {
		return h.Uploads.Finish(ctx, id, in)
	})
}

// Separate is POST /api/receipts/:id/separate.
func (h ReceiptUploadHandler) Separate(c *gin.Context) { h.one(c, h.Uploads.Separate) }

// Again is POST /api/receipts/:id/read.
func (h ReceiptUploadHandler) Again(c *gin.Context) { h.one(c, h.Uploads.Again) }

// Clear is DELETE /api/receipts/:id.
func (h ReceiptUploadHandler) Clear(c *gin.Context) {
	h.one(c, func(ctx context.Context, id uuid.UUID) (model.ReceiptUploadView, error) {
		return model.ReceiptUploadView{ID: id}, h.Uploads.Clear(ctx, id)
	})
}

// File is GET /api/receipts/:id/file.
func (h ReceiptUploadHandler) File(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Error while parsing id"})
		return
	}
	upload, reader, err := h.Uploads.File(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "bill not found"})
		return
	}
	defer reader.Close()
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.DataFromReader(http.StatusOK, upload.SizeBytes, upload.MimeType, reader, nil)
}

func (h ReceiptUploadHandler) one(c *gin.Context, run func(context.Context, uuid.UUID) (model.ReceiptUploadView, error)) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Error while parsing id"})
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
		c.JSON(http.StatusNotFound, gin.H{"error": "That bill isn't there any more."})
	case errors.As(err, &e) && e.Code == errs.CodeInvalidArgument:
		c.JSON(http.StatusBadRequest, gin.H{"error": e.Message})
	case errors.As(err, &e) && e.Code == errs.CodeJobInvalidState:
		c.JSON(http.StatusConflict, gin.H{"error": e.Message})
	default:
		logger.Logger(c.Request.Context()).Error("bill request failed", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Couldn't do that right now. Try again."})
	}
}
