package handler

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type StatementHandler interface {
	Upload(c *gin.Context)
	List(c *gin.Context)
	Get(c *gin.Context)
	SetSectionAccount(c *gin.Context)
	CreateMissing(c *gin.Context)
	LinkRow(c *gin.Context)
	UnlinkRow(c *gin.Context)
	Link(c *gin.Context)
	EditRow(c *gin.Context)
	RevertRow(c *gin.Context)
	SetRowEMI(c *gin.Context)
	SetAside(c *gin.Context)
	AddDifference(c *gin.Context)
	Retry(c *gin.Context)
	Delete(c *gin.Context)
	File(c *gin.Context)
	PDF(c *gin.Context)
	ListPasswords(c *gin.Context)
	SetPassword(c *gin.Context)
}

type statementHandler struct {
	service service.StatementService
}

func NewStatementHandler(service service.StatementService) StatementHandler {
	return &statementHandler{service: service}
}

// Upload takes one PDF or bank-exported CSV (`file`), an optional default `accountId` and an
// optional `password`, and answers 202 with the new import while cipher reads
// it (the import's jobId). A file already uploaded answers 200 with the
// existing import. A wrong password shows up later, as the import's error.
func (h *statementHandler) Upload(c *gin.Context) {
	ctx := c.Request.Context()

	// headroom over the file cap for the other form fields and multipart framing
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxStatementSizeBytes+64<<10)

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{
				"error": fmt.Sprintf("statement exceeds the %dMB limit", service.MaxStatementSizeBytes>>20),
			})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "multipart 'file' field is required"})
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, service.MaxStatementSizeBytes+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "could not read the uploaded file"})
		return
	}
	if len(data) > service.MaxStatementSizeBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{
			"error": fmt.Sprintf("statement exceeds the %dMB limit", service.MaxStatementSizeBytes>>20),
		})
		return
	}

	var accountID *uuid.UUID
	if raw := strings.TrimSpace(c.PostForm("accountId")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid accountId"})
			return
		}
		accountID = &id
	}

	imp, duplicate, err := h.service.Upload(ctx, header.Filename, data, c.PostForm("password"), accountID)
	if err != nil {
		writeStatementError(c, err)
		return
	}
	service.PresentStatement(ctx, imp)
	if duplicate {
		c.JSON(http.StatusOK, gin.H{"import": imp, "duplicate": true})
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"import": imp, "duplicate": false})
}

func (h *statementHandler) List(c *gin.Context) {
	imports, err := h.service.List(c.Request.Context())
	if err != nil {
		writeStatementError(c, err)
		return
	}
	for i := range imports {
		service.PresentStatement(c.Request.Context(), &imports[i])
	}
	c.JSON(http.StatusOK, imports)
}

func (h *statementHandler) Get(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	rec, err := h.service.Reconcile(c.Request.Context(), id)
	if err != nil {
		writeStatementError(c, err)
		return
	}
	service.PresentReconciliation(c.Request.Context(), rec)
	c.JSON(http.StatusOK, rec)
}

func (h *statementHandler) SetSectionAccount(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	section, err := strconv.Atoi(c.Param("section"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid section"})
		return
	}
	var req model.StatementSectionAccountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	rec, err := h.service.SetSectionAccount(c.Request.Context(), id, section, req.AccountID)
	if err != nil {
		writeStatementError(c, err)
		return
	}
	service.PresentReconciliation(c.Request.Context(), rec)
	c.JSON(http.StatusOK, rec)
}

func (h *statementHandler) LinkRow(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	var req model.StatementLinkReq
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs()) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "transactionIds is required"})
		return
	}
	rec, err := h.service.LinkRow(c.Request.Context(), id, c.Param("rowId"), req.IDs())
	if err != nil {
		writeStatementError(c, err)
		return
	}
	service.PresentReconciliation(c.Request.Context(), rec)
	c.JSON(http.StatusOK, rec)
}

// Link links several rows and transactions at once: {rowIds, transactionIds}.
func (h *statementHandler) Link(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	var req model.StatementLinksReq
	if err := c.ShouldBindJSON(&req); err != nil || len(req.RowIDs) == 0 || len(req.TransactionIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "rowIds and transactionIds are required"})
		return
	}
	rec, err := h.service.Link(c.Request.Context(), id, req.RowIDs, req.TransactionIDs)
	if err != nil {
		writeStatementError(c, err)
		return
	}
	service.PresentReconciliation(c.Request.Context(), rec)
	c.JSON(http.StatusOK, rec)
}

// EditRow corrects a row read wrong: any of date, description, amount,
// direction.
func (h *statementHandler) EditRow(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	var req model.StatementRowEditReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	rec, err := h.service.EditRow(c.Request.Context(), id, c.Param("rowId"), req)
	if err != nil {
		writeStatementError(c, err)
		return
	}
	service.PresentReconciliation(c.Request.Context(), rec)
	c.JSON(http.StatusOK, rec)
}

// RevertRow puts back what the statement was read as.
func (h *statementHandler) RevertRow(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	rec, err := h.service.RevertRow(c.Request.Context(), id, c.Param("rowId"))
	if err != nil {
		writeStatementError(c, err)
		return
	}
	service.PresentReconciliation(c.Request.Context(), rec)
	c.JSON(http.StatusOK, rec)
}

func (h *statementHandler) UnlinkRow(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	rec, err := h.service.UnlinkRow(c.Request.Context(), id, c.Param("rowId"))
	if err != nil {
		writeStatementError(c, err)
		return
	}
	service.PresentReconciliation(c.Request.Context(), rec)
	c.JSON(http.StatusOK, rec)
}

func (h *statementHandler) SetAside(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	section, err := strconv.Atoi(c.Param("section"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid section"})
		return
	}
	txnID, err := uuid.Parse(c.Param("transactionId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid transaction id"})
		return
	}
	var req model.StatementSetAsideReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	rec, err := h.service.SetAside(c.Request.Context(), id, section, txnID, req.SetAside)
	if err != nil {
		writeStatementError(c, err)
		return
	}
	service.PresentReconciliation(c.Request.Context(), rec)
	c.JSON(http.StatusOK, rec)
}

func (h *statementHandler) SetRowEMI(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	var req model.StatementRowEMIReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	rec, err := h.service.SetRowEMI(c.Request.Context(), id, c.Param("rowId"), req.EMI)
	if err != nil {
		writeStatementError(c, err)
		return
	}
	service.PresentReconciliation(c.Request.Context(), rec)
	c.JSON(http.StatusOK, rec)
}

func (h *statementHandler) AddDifference(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	var req model.StatementDifferenceReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	rec, err := h.service.AddDifference(c.Request.Context(), id, c.Param("rowId"), req)
	if err != nil {
		writeStatementError(c, err)
		return
	}
	service.PresentReconciliation(c.Request.Context(), rec)
	c.JSON(http.StatusOK, rec)
}

func (h *statementHandler) CreateMissing(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	var req model.StatementCreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	res, err := h.service.CreateMissing(c.Request.Context(), id, req)
	if err != nil {
		writeStatementError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *statementHandler) Retry(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	imp, err := h.service.Retry(c.Request.Context(), id)
	if err != nil {
		writeStatementError(c, err)
		return
	}
	service.PresentStatement(c.Request.Context(), imp)
	c.JSON(http.StatusAccepted, imp)
}

func (h *statementHandler) Delete(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	if err := h.service.Delete(c.Request.Context(), id); err != nil {
		writeStatementError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// File serves the uploaded PDF or CSV, inline unless ?download=true. A locked PDF
// stays locked: the viewer asks for its password.
func (h *statementHandler) File(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	imp, f, err := h.service.File(c.Request.Context(), id)
	if err != nil {
		writeStatementError(c, err)
		return
	}
	defer f.Close()

	disposition := "inline"
	if c.Query("download") == "true" {
		disposition = "attachment"
	}
	contentType := "application/pdf"
	if strings.EqualFold(path.Ext(imp.FilePath), ".csv") {
		contentType = "text/csv; charset=utf-8"
	}
	c.Header("Content-Type", contentType)
	c.Header("Content-Disposition", fmt.Sprintf("%s; filename=%q", disposition, imp.FileName))
	c.Header("Cache-Control", "private, no-store")
	http.ServeContent(c.Writer, c.Request, imp.FileName, imp.CreatedAt, f)
}

// PDF serves the statement's rows drawn as a PDF, inline unless ?download=true.
func (h *statementHandler) PDF(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	imp, data, err := h.service.RenderPDF(c.Request.Context(), id)
	if err != nil {
		writeStatementError(c, err)
		return
	}
	disposition := "inline"
	if c.Query("download") == "true" {
		disposition = "attachment"
	}
	name := strings.TrimSuffix(imp.FileName, path.Ext(imp.FileName)) + ".pdf"
	c.Header("Content-Disposition", fmt.Sprintf("%s; filename=%q", disposition, name))
	c.Header("Cache-Control", "private, no-store")
	c.Data(http.StatusOK, "application/pdf", data)
}

// ListPasswords returns the accounts that have a statement password saved.
// The passwords themselves are never sent back.
func (h *statementHandler) ListPasswords(c *gin.Context) {
	ids, err := h.service.StatementPasswordAccounts(c.Request.Context())
	if err != nil {
		writeStatementError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"accountIds": ids})
}

// SetPassword saves the password that opens an account's statement PDFs, so
// statements fetched from email can be read. An empty password removes it.
func (h *statementHandler) SetPassword(c *gin.Context) {
	accountID, err := uuid.Parse(c.Param("accountId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid account id"})
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	if err := h.service.SetStatementPassword(c.Request.Context(), accountID, body.Password); err != nil {
		writeStatementError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func statementID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid statement id"})
		return uuid.Nil, false
	}
	return id, true
}

func writeStatementError(c *gin.Context, err error) {
	var e *errs.Error
	switch {
	case errors.Is(err, service.ErrStatementNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrStatementChanged):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrStatementNotReady):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrStatementNoFile):
		c.JSON(http.StatusNotFound, gin.H{"error": "this statement was uploaded before PDFs were kept; upload it again to view it"})
	case errors.As(err, &e) && e.Code == errs.CodeInvalidArgument:
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.As(err, &e) && e.Code == errs.CodeAdapterNotConfigured:
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": e.Message})
	case errors.As(err, &e) && e.Code == errs.CodeJobEnqueueFailed:
		logger.Logger(c.Request.Context()).Error("statement job not queued", "error", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "statements can't be read right now; try again later"})
	default:
		logger.Logger(c.Request.Context()).Error("statement request failed", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}
