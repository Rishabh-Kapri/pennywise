package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type transactionQueries interface {
	GetAll(ctx context.Context) ([]model.Transaction, error)
	GetAllNormalized(
		ctx context.Context,
		filter *model.TransactionFilter,
	) (model.PaginatedResponse[model.Transaction], error)
	GetFacets(ctx context.Context, filter *model.TransactionFilter) (model.TransactionFacets, error)
}

type transactionWriter interface {
	Create(ctx context.Context, txn model.Transaction) ([]model.Transaction, error)
	Update(ctx context.Context, id uuid.UUID, txn model.Transaction, ifMatch *int64) (int64, error)
}

type transactionReview interface {
	UpdateStatus(ctx context.Context, id uuid.UUID, status model.TransactionStatus, ifMatch *int64) (int64, error)
	BulkApprove(ctx context.Context, versions map[uuid.UUID]int64) error
}

type transactionLocations interface {
	UpdateLocation(
		ctx context.Context,
		id uuid.UUID,
		req model.TransactionLocationReq,
		ifMatch *int64,
	) (*model.Transaction, error)
}

type transactionDeletion interface {
	DeleteById(ctx context.Context, id uuid.UUID, ifMatch *int64) error
	BulkDelete(ctx context.Context, ids []uuid.UUID, versions map[uuid.UUID]int64) (int, error)
}

type TransactionHandler struct {
	Queries   transactionQueries
	Writer    transactionWriter
	Review    transactionReview
	Locations transactionLocations
	Deletion  transactionDeletion
}

// transactionIDURI is the :id path param of the transaction routes.
type transactionIDURI struct {
	ID string `uri:"id" binding:"required,uuid"`
}

// bindTransactionID reads :id, or answers 400 and returns false.
func bindTransactionID(c *gin.Context) (uuid.UUID, bool) {
	var uri transactionIDURI
	if err := c.ShouldBindUri(&uri); err != nil {
		refuse(c, http.StatusBadRequest, "invalid transaction id")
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
		refuse(c, http.StatusBadRequest, `If-Match must be one strong ETag, like "7"`)
		return nil, false
	}
	version, err := strconv.ParseInt(unquoted, 10, 64)
	if err != nil || version < 1 {
		refuse(c, http.StatusBadRequest, "If-Match must hold a transaction version")
		return nil, false
	}
	return &version, true
}

// answerVersion sends the written transaction with its new version as the ETag,
// the value the client puts in If-Match on its next write.
func answerVersion(c *gin.Context, version int64, body any, err error, errStatus int) {
	if versionConflict(c, err) {
		return
	}
	if err == nil {
		c.Header("ETag", strconv.Quote(strconv.FormatInt(version, 10)))
	}
	answer(c, http.StatusOK, body, err, errStatus)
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

func (h TransactionHandler) List(c *gin.Context) {
	transactions, err := h.Queries.GetAll(c.Request.Context())
	answer(c, http.StatusOK, transactions, err, http.StatusInternalServerError)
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
		refuse(c, http.StatusBadRequest, bindingError(err))
		return model.TransactionFilter{}, false
	}

	filter := model.TransactionFilter{
		Limit:        q.Limit,
		GroupBy:      &q.GroupBy,
		SortOrder:    q.SortOrder,
		CursorString: q.Cursor,
	}
	for _, param := range []struct {
		name string
		ids  []string
		into *[]uuid.UUID
	}{
		{"id", idParam(q.IDs, q.ID), &filter.IDs},
		{"accountId", idParam(q.AccountIDs, q.AccountID), &filter.AccountIDs},
		{"categoryId", idParam(q.CategoryIDs, q.CategoryID), &filter.CategoryIDs},
		{"payeeId", idParam(q.PayeeIDs, q.PayeeID), &filter.PayeeIDs},
		{"tagId", idParam(q.TagIDs, q.TagID), &filter.TagIDs},
	} {
		ids, err := stringToUUIDs(param.ids)
		if err != nil {
			refuse(c, http.StatusBadRequest, "Error while parsing "+param.name)
			return model.TransactionFilter{}, false
		}
		*param.into = ids
	}
	if note := strings.TrimSpace(q.Note); note != "" {
		filter.Note = &note
	}
	if q.StartDate != "" {
		filter.StartDate = &q.StartDate
	}
	if q.EndDate != "" {
		filter.EndDate = &q.EndDate
	}
	if q.Status != "" {
		status := model.TransactionStatus(q.Status)
		filter.Status = &status
	}
	return filter, true
}

func (h TransactionHandler) ListNormalized(c *gin.Context) {
	if filter, ok := bindTransactionFilter(c); ok {
		transactions, err := h.Queries.GetAllNormalized(c.Request.Context(), &filter)
		answer(c, http.StatusOK, transactions, err, http.StatusInternalServerError)
	}
}

// Facets is GET /transactions/facets: the payees, accounts, categories and tags found in
// the transactions the same filters as ListNormalized match.
func (h TransactionHandler) Facets(c *gin.Context) {
	if filter, ok := bindTransactionFilter(c); ok {
		facets, err := h.Queries.GetFacets(c.Request.Context(), &filter)
		answer(c, http.StatusOK, facets, err, http.StatusInternalServerError)
	}
}

func (h TransactionHandler) Create(c *gin.Context) {
	var body model.Transaction
	if !bindJSON(c, &body) {
		return
	}
	created, err := h.Writer.Create(c.Request.Context(), body)
	answer(c, http.StatusCreated, created, err, http.StatusBadRequest)
}

// bindVersioned reads what every versioned write takes: the transaction's id
// and the If-Match version.
func bindVersioned(c *gin.Context) (id uuid.UUID, ifMatch *int64, ok bool) {
	if id, ok = bindTransactionID(c); ok {
		ifMatch, ok = bindIfMatch(c)
	}
	return id, ifMatch, ok
}

func (h TransactionHandler) Update(c *gin.Context) {
	var body model.Transaction
	id, ifMatch, ok := bindVersioned(c)
	if !ok || !bindJSON(c, &body) {
		return
	}
	version, err := h.Writer.Update(c.Request.Context(), id, body, ifMatch)
	body.ID, body.Version = id, version
	answerVersion(c, version, body, err, http.StatusBadRequest)
}

func (h TransactionHandler) UpdateLocation(c *gin.Context) {
	var body model.TransactionLocationReq
	id, ifMatch, ok := bindVersioned(c)
	if !ok || !bindJSON(c, &body) {
		return
	}
	updated, err := h.Locations.UpdateLocation(c.Request.Context(), id, body, ifMatch)
	var version int64
	if updated != nil {
		version = updated.Version
	}
	answerVersion(c, version, updated, err, http.StatusBadRequest)
}

func (h TransactionHandler) UpdateStatus(c *gin.Context) {
	var body model.TransactionStatusReq
	id, ifMatch, ok := bindVersioned(c)
	if !ok || !bindJSON(c, &body) {
		return
	}
	version, err := h.Review.UpdateStatus(c.Request.Context(), id, body.Status, ifMatch)
	if errs.HasCode(err, errs.CodeTransactionInvalidStatus) {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error(), "code": errs.CodeTransactionInvalidStatus})
		return
	}
	answerVersion(c, version, gin.H{"version": version}, err, http.StatusBadRequest)
}

// maxBulkDelete bounds one request, which runs in a single database transaction.
const maxBulkDelete = 500

type bulkDeleteRequest struct {
	IDs []uuid.UUID `json:"ids" binding:"required,min=1,dive,required"`
	// Versions is each id's version as the user saw it. Older apps leave it out.
	Versions map[uuid.UUID]int64 `json:"versions"`
}

// versionsMatchIDs reports whether versions is left out or covers exactly the
// ids, so a partly versioned batch can't delete a row unchecked.
func (r bulkDeleteRequest) versionsMatchIDs() bool {
	if r.Versions == nil {
		return true
	}
	ids := make(map[uuid.UUID]struct{}, len(r.IDs))
	for _, id := range r.IDs {
		if _, ok := r.Versions[id]; !ok {
			return false
		}
		ids[id] = struct{}{}
	}
	return len(ids) == len(r.Versions)
}

func (h TransactionHandler) BulkDelete(c *gin.Context) {
	var body bulkDeleteRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		refuse(c, http.StatusBadRequest, bindingError(err))
		return
	}
	if len(body.IDs) > maxBulkDelete {
		refuse(c, http.StatusBadRequest, fmt.Sprintf("at most %d transactions at a time", maxBulkDelete))
		return
	}
	if !body.versionsMatchIDs() {
		refuse(c, http.StatusBadRequest, "versions must have one entry for each id")
		return
	}
	deleted, err := h.Deletion.BulkDelete(c.Request.Context(), body.IDs, body.Versions)
	if !versionConflict(c, err) {
		answer(c, http.StatusOK, gin.H{"deleted": deleted}, err, http.StatusInternalServerError)
	}
}

func (h TransactionHandler) DeleteById(c *gin.Context) {
	id, ifMatch, ok := bindVersioned(c)
	if !ok {
		return
	}
	err := h.Deletion.DeleteById(c.Request.Context(), id, ifMatch)
	if !versionConflict(c, err) {
		answer(c, http.StatusOK, nil, err, http.StatusInternalServerError)
	}
}

func (h TransactionHandler) BulkApprove(c *gin.Context) {
	var body struct {
		Versions map[uuid.UUID]int64 `json:"versions"`
	}
	if c.ShouldBindJSON(&body) != nil || len(body.Versions) == 0 || len(body.Versions) > maxBulkDelete {
		refuse(c, http.StatusBadRequest, "Select 1–500 transactions")
		return
	}
	if err := h.Review.BulkApprove(c.Request.Context(), body.Versions); err != nil {
		refuse(c, http.StatusConflict, "Approval failed. Refresh and check the selected transactions.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"approved": len(body.Versions)})
}
