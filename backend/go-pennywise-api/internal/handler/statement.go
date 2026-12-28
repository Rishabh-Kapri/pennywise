package handler

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type StatementHandler struct {
	Uploads    *service.StatementUploads
	Imports    *service.StatementImports
	Jobs       *service.StatementJobs
	Reconciler *service.StatementReconciler
}

// Upload takes one PDF or bank-exported CSV (`file`), an optional default `accountId` and an
// optional `password`, and answers 202 with the new import while cipher reads
// it (the import's jobId). A file already uploaded answers 200 with the
// existing import. A wrong password shows up later, as the import's error.
func (h StatementHandler) Upload(c *gin.Context) {
	ctx := c.Request.Context()

	tooLarge := fmt.Sprintf("statement exceeds the %dMB limit", service.MaxStatementSizeBytes>>20)
	// headroom over the file cap for the other form fields and multipart framing
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxStatementSizeBytes+64<<10)

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			refuse(c, http.StatusRequestEntityTooLarge, tooLarge)
			return
		}
		refuse(c, http.StatusBadRequest, "multipart 'file' field is required")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, service.MaxStatementSizeBytes+1))
	if err != nil {
		refuse(c, http.StatusBadRequest, "could not read the uploaded file")
		return
	}
	if len(data) > service.MaxStatementSizeBytes {
		refuse(c, http.StatusRequestEntityTooLarge, tooLarge)
		return
	}

	var accountID *uuid.UUID
	if raw := strings.TrimSpace(c.PostForm("accountId")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			refuse(c, http.StatusBadRequest, "invalid accountId")
			return
		}
		accountID = &id
	}

	imp, duplicate, err := h.Uploads.Upload(ctx, header.Filename, data, c.PostForm("password"), accountID)
	if err != nil {
		writeStatementError(c, err)
		return
	}
	service.PresentStatement(ctx, imp)
	status := http.StatusAccepted
	if duplicate {
		status = http.StatusOK
	}
	c.JSON(status, gin.H{"import": imp, "duplicate": duplicate})
}

func (h StatementHandler) List(c *gin.Context) {
	imports, err := h.Imports.List(c.Request.Context())
	for i := range imports {
		service.PresentStatement(c.Request.Context(), &imports[i])
	}
	answerStatement(c, http.StatusOK, imports, err)
}

func (h StatementHandler) Get(c *gin.Context) {
	if id, ok := statementID(c); ok {
		answerReconciliation(c)(h.Reconciler.Reconcile(c.Request.Context(), id))
	}
}

func (h StatementHandler) Retry(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	imp, err := h.Jobs.Retry(c.Request.Context(), id)
	if err == nil {
		service.PresentStatement(c.Request.Context(), imp)
	}
	answerStatement(c, http.StatusAccepted, imp, err)
}

func (h StatementHandler) Delete(c *gin.Context) {
	if id, ok := statementID(c); ok {
		answerStatement(c, http.StatusNoContent, nil, h.Imports.Delete(c.Request.Context(), id))
	}
}

// File serves the uploaded PDF or CSV, inline unless ?download=true. A locked PDF
// stays locked: the viewer asks for its password.
func (h StatementHandler) File(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	imp, f, err := h.Imports.File(c.Request.Context(), id)
	if err != nil {
		writeStatementError(c, err)
		return
	}
	defer f.Close()
	contentType := "application/pdf"
	if strings.EqualFold(path.Ext(imp.FilePath), ".csv") {
		contentType = "text/csv; charset=utf-8"
	}
	fileHeaders(c, imp.FileName, contentType)
	http.ServeContent(c.Writer, c.Request, imp.FileName, imp.CreatedAt, f)
}

// PDF serves the statement's rows drawn as a PDF, inline unless ?download=true.
func (h StatementHandler) PDF(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	imp, data, err := h.Imports.RenderPDF(c.Request.Context(), id)
	if err != nil {
		writeStatementError(c, err)
		return
	}
	fileHeaders(c, strings.TrimSuffix(imp.FileName, path.Ext(imp.FileName))+".pdf", "application/pdf")
	c.Data(http.StatusOK, "application/pdf", data)
}

func statementID(c *gin.Context) (uuid.UUID, bool) {
	return pathUUID(c, "id", "invalid statement id")
}

func statementSection(c *gin.Context) (id uuid.UUID, section int, ok bool) {
	if id, ok = statementID(c); !ok {
		return id, 0, false
	}
	section, err := strconv.Atoi(c.Param("section"))
	if err != nil {
		refuse(c, http.StatusBadRequest, "invalid section")
	}
	return id, section, err == nil
}

// answerReconciliation sends a statement after a change, showing only what the
// member may see of it.
func answerReconciliation(c *gin.Context) func(*model.StatementReconciliation, error) {
	return func(rec *model.StatementReconciliation, err error) {
		if err == nil {
			service.PresentReconciliation(c.Request.Context(), rec)
		}
		answerStatement(c, http.StatusOK, rec, err)
	}
}

func answerStatement(c *gin.Context, status int, body any, err error) {
	if err != nil {
		writeStatementError(c, err)
		return
	}
	send(c, status, body)
}

func writeStatementError(c *gin.Context, err error) {
	var e *errs.Error
	switch {
	case errors.Is(err, service.ErrStatementNotFound):
		fail(c, http.StatusNotFound, err)
	case errors.Is(err, service.ErrStatementChanged), errors.Is(err, service.ErrStatementNotReady):
		fail(c, http.StatusConflict, err)
	case errors.Is(err, service.ErrStatementNoFile):
		refuse(c, http.StatusNotFound, "this statement was uploaded before PDFs were kept; upload it again to view it")
	case errors.As(err, &e) && e.Code == errs.CodeInvalidArgument:
		fail(c, http.StatusBadRequest, err)
	case errors.As(err, &e) && e.Code == errs.CodeAdapterNotConfigured:
		refuse(c, http.StatusServiceUnavailable, e.Message)
	case errors.As(err, &e) && e.Code == errs.CodeJobEnqueueFailed:
		logger.Logger(c.Request.Context()).Error("statement job not queued", "error", err)
		refuse(c, http.StatusServiceUnavailable, "statements can't be read right now; try again later")
	default:
		logger.Logger(c.Request.Context()).Error("statement request failed", "error", err)
		fail(c, http.StatusInternalServerError, err)
	}
}
