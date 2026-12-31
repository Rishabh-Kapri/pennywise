package handler

import (
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type DocumentHandler struct {
	Service *service.DocumentService
	Library service.ReceiptLibrary
}

func (h DocumentHandler) Upload(c *gin.Context) {
	transactionID, ok := pathUUID(c, "id", "Error while parsing id")
	if !ok {
		return
	}
	// bound the whole request body before touching the multipart reader
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxDocumentSizeBytes)
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		refuseMultipart(c, err, "file", service.MaxDocumentSizeBytes, "multipart 'file' field is required")
		return
	}
	defer file.Close()

	doc, err := h.Service.Upload(c.Request.Context(), transactionID, header.Filename, file)
	if err == nil {
		h.Library.Attached(c.Request.Context(), transactionID)
	}
	answer(c, http.StatusCreated, doc, err, http.StatusBadRequest)
}

// UploadScan takes the pages of a multi-page capture (repeated `pages` parts,
// in order) and stores them as one PDF.
func (h DocumentHandler) UploadScan(c *gin.Context) {
	transactionID, ok := pathUUID(c, "id", "Error while parsing id")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxScanTotalBytes)
	const missing = "multipart 'pages' parts are required"
	form, err := c.MultipartForm()
	if err != nil {
		refuseMultipart(c, err, "scan", service.MaxScanTotalBytes, missing)
		return
	}
	headers := form.File["pages"]
	if len(headers) == 0 {
		refuse(c, http.StatusBadRequest, missing)
		return
	}
	if len(headers) > service.MaxScanPages {
		refuse(c, http.StatusBadRequest, fmt.Sprintf("a scan can have at most %d pages", service.MaxScanPages))
		return
	}

	pages := make([]service.ScanPage, 0, len(headers))
	for _, header := range headers {
		data, err := readPart(header)
		if err != nil {
			refuse(c, http.StatusBadRequest, "could not read an uploaded page")
			return
		}
		pages = append(pages, service.ScanPage{Name: header.Filename, Data: data})
	}

	doc, err := h.Service.UploadScan(c.Request.Context(), transactionID, pages)
	if err == nil {
		h.Library.Attached(c.Request.Context(), transactionID)
	}
	answer(c, http.StatusCreated, doc, err, http.StatusBadRequest)
}

// refuseMultipart says why an upload couldn't be read: over the limit (what
// names the upload), or the part is missing.
func refuseMultipart(c *gin.Context, err error, what string, limit int64, missing string) {
	if _, tooLarge := err.(*http.MaxBytesError); tooLarge {
		refuse(c, http.StatusRequestEntityTooLarge, fmt.Sprintf("%s exceeds the %dMB limit", what, limit>>20))
		return
	}
	refuse(c, http.StatusBadRequest, missing)
}

func readPart(header *multipart.FileHeader) ([]byte, error) {
	file, err := header.Open()
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}

func (h DocumentHandler) ListByTransaction(c *gin.Context) {
	if id, ok := pathUUID(c, "id", "Error while parsing id"); ok {
		docs, err := h.Service.ListByTransaction(c.Request.Context(), id)
		answer(c, http.StatusOK, docs, err, http.StatusInternalServerError)
	}
}

// List serves the budget-wide document library:
// GET /api/documents?search=&type=image|pdf&startDate=&endDate=&transactions=id,id&limit=&offset=
func (h DocumentHandler) List(c *gin.Context) {
	filter := model.DocumentFilter{
		Search:    c.Query("search"),
		Kind:      model.DocumentKind(c.Query("type")),
		StartDate: c.Query("startDate"),
		EndDate:   c.Query("endDate"),
	}
	if ids := c.Query("transactions"); ids != "" {
		for id := range strings.SplitSeq(ids, ",") {
			parsed, err := uuid.Parse(id)
			if err != nil {
				refuse(c, http.StatusBadRequest, "transactions must be ids")
				return
			}
			filter.TransactionIDs = append(filter.TransactionIDs, parsed)
		}
	}
	// Bad paging numbers fall back to the defaults rather than 400: a stray
	// query param shouldn't stop the library from rendering.
	if limit, err := strconv.Atoi(c.Query("limit")); err == nil {
		filter.Limit = limit
	}
	if offset, err := strconv.Atoi(c.Query("offset")); err == nil {
		filter.Offset = offset
	}
	result, err := h.Library.List(c.Request.Context(), filter)
	answer(c, http.StatusOK, result, err, http.StatusBadRequest)
}

// Automation is GET /api/documents/reading: whether receipts are read when
// attached, and how many were never read.
func (h DocumentHandler) Automation(c *gin.Context) {
	view, err := h.Library.Automation(c.Request.Context())
	answerStatus(c, http.StatusOK, view, err)
}

func (h DocumentHandler) SetAutomatic(c *gin.Context) {
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || in.Enabled == nil {
		refuse(c, http.StatusBadRequest, "Choose on or off.")
		return
	}
	view, err := h.Library.SetAutomatic(c.Request.Context(), *in.Enabled)
	answerStatus(c, http.StatusOK, view, err)
}

// CatchUp reads every receipt that was never read.
func (h DocumentHandler) CatchUp(c *gin.Context) {
	view, err := h.Library.CatchUp(c.Request.Context())
	answerStatus(c, http.StatusAccepted, view, err)
}

func (h DocumentHandler) Content(c *gin.Context) {
	id, ok := pathUUID(c, "docId", "Error while parsing docId")
	if !ok {
		return
	}
	doc, reader, err := h.Service.Content(c.Request.Context(), id)
	if err != nil {
		fail(c, http.StatusNotFound, err)
		return
	}
	defer reader.Close()

	fileHeaders(c, doc.FileName, doc.MimeType)
	c.Header("Content-Length", strconv.FormatInt(doc.SizeBytes, 10))
	http.ServeContent(c.Writer, c.Request, doc.FileName, doc.UpdatedAt, reader)
}

func (h DocumentHandler) Delete(c *gin.Context) {
	if id, ok := pathUUID(c, "docId", "Error while parsing docId"); ok {
		answer(c, http.StatusOK, nil, h.Service.Delete(c.Request.Context(), id), http.StatusBadRequest)
	}
}
