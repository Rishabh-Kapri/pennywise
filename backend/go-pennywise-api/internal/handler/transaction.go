package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
)

type TransactionHandler interface {
	List(c *gin.Context)
	ListNormalized(c *gin.Context)
	Facets(c *gin.Context)
	Create(c *gin.Context)
	Update(c *gin.Context)
	UpdateLocation(c *gin.Context)
	UpdateStatus(c *gin.Context)
	BackfillLearning(c *gin.Context)
	LearningStatus(c *gin.Context)
	// DeleteById deletes a transaction by its ID.
	// It retrieves the budget context and the transaction ID from the request parameters,
	// parses the ID, and then calls the service to perform the deletion.
	// Returns appropriate HTTP status and message based on the outcome.
	DeleteById(c *gin.Context)
	// BulkDelete is POST /transactions/bulk-delete.
	BulkApprove(c *gin.Context)
	BulkDelete(c *gin.Context)
}

type transactionHandler struct {
	service service.TransactionService
}

func NewTransactionHandler(service service.TransactionService) TransactionHandler {
	return &transactionHandler{service: service}
}

// transactionIDURI is the :id path param of the transaction routes.
type transactionIDURI struct {
	ID string `uri:"id" binding:"required,uuid"`
}

// bindTransactionID reads :id, or answers 400 and returns false.
func bindTransactionID(c *gin.Context) (uuid.UUID, bool) {
	var uri transactionIDURI
	if err := c.ShouldBindUri(&uri); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid transaction id"})
		return uuid.Nil, false
	}
	// The uuid rule already checked the format.
	return uuid.MustParse(uri.ID), true
}

// bindIfMatch reads the If-Match header: the transaction version the client
// last read, sent as a strong ETag ("7"). No header, or "*", means the client
// isn't checking (older apps), so it returns nil. Anything else answers 400
// and returns false: a weak ETag (W/"...") or a list can never match a single
// version, and silently skipping the check would hide the client's bug.
func bindIfMatch(c *gin.Context) (*int64, bool) {
	raw := strings.TrimSpace(c.GetHeader("If-Match"))
	if raw == "" || raw == "*" {
		return nil, true
	}
	unquoted, err := strconv.Unquote(raw)
	if err != nil || !strings.HasPrefix(raw, `"`) {
		c.JSON(http.StatusBadRequest, gin.H{"error": `If-Match must be one strong ETag, like "7"`})
		return nil, false
	}
	version, err := strconv.ParseInt(unquoted, 10, 64)
	if err != nil || version < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "If-Match must hold a transaction version"})
		return nil, false
	}
	return &version, true
}

// setVersionETag sends the transaction's version as its ETag, the value the
// client puts in If-Match on its next write.
func setVersionETag(c *gin.Context, version int64) {
	c.Header("ETag", strconv.Quote(strconv.FormatInt(version, 10)))
}

// versionConflict answers 412 when err says the client's copy is stale, and
// reports whether it did.
func versionConflict(c *gin.Context, err error) bool {
	if !errs.HasCode(err, errs.CodeTransactionVersionConflict) {
		return false
	}
	c.JSON(http.StatusPreconditionFailed, gin.H{"error": err.Error(), "code": errs.CodeTransactionVersionConflict})
	return true
}

// listTransactionsQuery is the query string of ListNormalized. Each ID
// filter comes either repeated (accountId[]=a&accountId[]=b) or as one
// comma-joined value (accountId=a,b).
type listTransactionsQuery struct {
	ID          string   `form:"id"`
	IDs         []string `form:"id[]"`
	AccountID   string   `form:"accountId"`
	AccountIDs  []string `form:"accountId[]"`
	CategoryID  string   `form:"categoryId"`
	CategoryIDs []string `form:"categoryId[]"`
	PayeeID     string   `form:"payeeId"`
	PayeeIDs    []string `form:"payeeId[]"`
	TagID       string   `form:"tagId"`
	TagIDs      []string `form:"tagId[]"`

	StartDate string `form:"startDate" binding:"omitempty,datetime=2006-01-02"`
	EndDate   string `form:"endDate"   binding:"omitempty,datetime=2006-01-02"`
	Note      string `form:"note"`
	Status    string `form:"status" binding:"omitempty,oneof=UNAPPROVED APPROVED REJECTED MANUAL"`

	Limit     uint64 `form:"limit,default=30"`
	GroupBy   string `form:"groupBy,default=month"`
	SortOrder string `form:"sortOrder,default=DESC" binding:"oneof=ASC DESC asc desc"`
	Cursor    string `form:"cursor"`
}

// idParam merges the two ways an ID filter can arrive.
func idParam(repeated []string, joined string) []string {
	if len(repeated) == 0 && strings.TrimSpace(joined) != "" {
		return []string{joined}
	}
	return repeated
}

// bindingError turns a binding failure into a short message naming the
// field, instead of the validator's "Key: 'X.Y' Error:Field validation ...".
func bindingError(err error) string {
	var verrs validator.ValidationErrors
	if errors.As(err, &verrs) && len(verrs) > 0 {
		f := verrs[0].Field()
		return "invalid " + strings.ToLower(f[:1]) + f[1:]
	}
	return err.Error()
}

func (h *transactionHandler) List(c *gin.Context) {
	ctx := c.Request.Context()

	transactions, err := h.service.GetAll(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, transactions)
}

func stringToUUIDs(ids []string) ([]uuid.UUID, error) {
	var filterIds []uuid.UUID

	// clients send either repeated params or a single comma-joined value,
	// so split every element before parsing
	for _, joined := range ids {
		for _, id := range strings.Split(joined, ",") {
			id = strings.TrimSpace(id)
			if id == "" {
				continue
			}
			parsedId, err := uuid.Parse(id)
			if err != nil {
				return nil, err
			}
			filterIds = append(filterIds, parsedId)
		}
	}

	return filterIds, nil
}

// bindTransactionFilter reads the list filters from the query string, or
// answers 400 and returns false.
func bindTransactionFilter(c *gin.Context) (model.TransactionFilter, bool) {
	var q listTransactionsQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": bindingError(err)})
		return model.TransactionFilter{}, false
	}

	txnIds := idParam(q.IDs, q.ID)
	accountIds := idParam(q.AccountIDs, q.AccountID)
	categoryIds := idParam(q.CategoryIDs, q.CategoryID)
	payeeIds := idParam(q.PayeeIDs, q.PayeeID)
	tagIds := idParam(q.TagIDs, q.TagID)

	txnFilter := model.TransactionFilter{
		Limit:        q.Limit,
		GroupBy:      &q.GroupBy,
		SortOrder:    q.SortOrder,
		CursorString: q.Cursor,
	}

	if len(txnIds) > 0 {
		ids, err := stringToUUIDs(txnIds)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Error while parsing id"})
			return model.TransactionFilter{}, false
		}
		txnFilter.IDs = ids
	}

	if len(accountIds) > 0 {
		ids, err := stringToUUIDs(accountIds)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Error while parsing accountId"})
			return model.TransactionFilter{}, false
		}
		txnFilter.AccountIDs = ids
	}

	if len(categoryIds) > 0 {
		ids, err := stringToUUIDs(categoryIds)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Error while parsing categoryId"})
			return model.TransactionFilter{}, false
		}
		txnFilter.CategoryIDs = ids
	}

	if len(payeeIds) > 0 {
		ids, err := stringToUUIDs(payeeIds)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Error while parsing payeeId"})
			return model.TransactionFilter{}, false
		}
		txnFilter.PayeeIDs = ids
	}

	if len(tagIds) > 0 {
		ids, err := stringToUUIDs(tagIds)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Error while parsing tagId"})
			return model.TransactionFilter{}, false
		}
		txnFilter.TagIDs = ids
	}

	if note := strings.TrimSpace(q.Note); note != "" {
		txnFilter.Note = &note
	}
	if q.StartDate != "" {
		txnFilter.StartDate = &q.StartDate
	}
	if q.EndDate != "" {
		txnFilter.EndDate = &q.EndDate
	}
	if q.Status != "" {
		status := model.TransactionStatus(q.Status)
		txnFilter.Status = &status
	}

	return txnFilter, true
}

func (h *transactionHandler) ListNormalized(c *gin.Context) {
	txnFilter, ok := bindTransactionFilter(c)
	if !ok {
		return
	}
	transactions, err := h.service.GetAllNormalized(c.Request.Context(), &txnFilter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, transactions)
}

// Facets is GET /transactions/facets: the payees, accounts, categories and tags found in
// the transactions the same filters as ListNormalized match.
func (h *transactionHandler) Facets(c *gin.Context) {
	txnFilter, ok := bindTransactionFilter(c)
	if !ok {
		return
	}
	facets, err := h.service.GetFacets(c.Request.Context(), &txnFilter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, facets)
}

func (h *transactionHandler) Create(c *gin.Context) {
	ctx := c.Request.Context()

	var body model.Transaction
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	createdTxns, err := h.service.Create(ctx, body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, createdTxns)
}

func (h *transactionHandler) Update(c *gin.Context) {
	ctx := c.Request.Context()
	parsedId, ok := bindTransactionID(c)
	if !ok {
		return
	}

	ifMatch, ok := bindIfMatch(c)
	if !ok {
		return
	}

	var body model.Transaction
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	version, err := h.service.Update(ctx, parsedId, body, ifMatch)
	if err != nil {
		if versionConflict(c, err) {
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	body.ID = parsedId
	body.Version = version
	setVersionETag(c, version)
	c.JSON(http.StatusOK, body)
}

func (h *transactionHandler) UpdateLocation(c *gin.Context) {
	ctx := c.Request.Context()
	parsedId, ok := bindTransactionID(c)
	if !ok {
		return
	}

	ifMatch, ok := bindIfMatch(c)
	if !ok {
		return
	}

	var body model.TransactionLocationReq
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updated, err := h.service.UpdateLocation(ctx, parsedId, body, ifMatch)
	if err != nil {
		if versionConflict(c, err) {
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	setVersionETag(c, updated.Version)
	c.JSON(http.StatusOK, updated)
}

func (h *transactionHandler) UpdateStatus(c *gin.Context) {
	ctx := c.Request.Context()
	parsedId, ok := bindTransactionID(c)
	if !ok {
		return
	}

	ifMatch, ok := bindIfMatch(c)
	if !ok {
		return
	}

	var body model.TransactionStatusReq
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	version, err := h.service.UpdateStatus(ctx, parsedId, body.Status, ifMatch)
	if err != nil {
		if versionConflict(c, err) {
			return
		}
		if errs.HasCode(err, errs.CodeTransactionInvalidStatus) {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error(), "code": errs.CodeTransactionInvalidStatus})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	setVersionETag(c, version)
	c.JSON(http.StatusOK, gin.H{"version": version})
}

// LearningStatus reports how many of the budget's predictions have taught the
// pipeline, so the UI can show whether a backfill is worth running.
func (h *transactionHandler) LearningStatus(c *gin.Context) {
	ctx := c.Request.Context()

	stats, err := h.service.LearningStatus(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stats)
}

// BackfillLearning kicks off learning over past predictions that never taught
// the pipeline. Returns as soon as the work is queued -- it runs in the
// background because every item costs two LLM round-trips and a page of them
// runs well past the proxy's request timeout. Poll LearningStatus for progress.
func (h *transactionHandler) BackfillLearning(c *gin.Context) {
	ctx := c.Request.Context()

	var body model.LearningBackfillRequest
	// An empty body is the common case: backfill the next page with defaults.
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}

	result, err := h.service.BackfillLearning(ctx, body)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if result.Started {
		c.JSON(http.StatusAccepted, result)
		return
	}
	// Nothing queued: either a run is already in flight or there is nothing
	// left to learn. Both are fine, neither started work.
	c.JSON(http.StatusOK, result)
}

// maxBulkDelete bounds one request, which runs in a single database transaction.
const maxBulkDelete = 500

type bulkDeleteRequest struct {
	IDs []uuid.UUID `json:"ids" binding:"required,min=1,dive,required"`
}

func (h *transactionHandler) BulkDelete(c *gin.Context) {
	var body bulkDeleteRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": bindingError(err)})
		return
	}
	if len(body.IDs) > maxBulkDelete {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("at most %d transactions at a time", maxBulkDelete)})
		return
	}

	deleted, err := h.service.BulkDelete(c.Request.Context(), body.IDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": deleted})
}

func (h *transactionHandler) DeleteById(c *gin.Context) {
	ctx := c.Request.Context()

	parsedId, ok := bindTransactionID(c)
	if !ok {
		return
	}

	ifMatch, ok := bindIfMatch(c)
	if !ok {
		return
	}

	err := h.service.DeleteById(ctx, parsedId, ifMatch)
	if err != nil {
		if versionConflict(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, nil)
}

func (h *transactionHandler) BulkApprove(c *gin.Context) {
	var body struct {
		Versions map[uuid.UUID]int64 `json:"versions"`
	}
	if c.ShouldBindJSON(&body) != nil || len(body.Versions) == 0 || len(body.Versions) > maxBulkDelete {
		c.JSON(400, gin.H{"error": "Select 1–500 transactions"})
		return
	}
	if err := h.service.BulkApprove(c.Request.Context(), body.Versions); err != nil {
		c.JSON(409, gin.H{"error": "Approval failed. Refresh and check the selected transactions."})
		return
	}
	c.JSON(200, gin.H{"approved": len(body.Versions)})
}
