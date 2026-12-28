package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// StatementRowHandler changes what a statement's rows say and what they're
// matched with.
type StatementRowHandler struct {
	Editor  *service.StatementEditor
	Links   *service.StatementLinks
	Booking *service.StatementBooking
}

func (h StatementRowHandler) SetSectionAccount(c *gin.Context) {
	var req model.StatementSectionAccountReq
	if id, section, ok := statementSection(c); ok && bindJSON(c, &req) {
		answerReconciliation(c)(h.Editor.SetSectionAccount(c.Request.Context(), id, section, req.AccountID))
	}
}

func (h StatementRowHandler) LinkRow(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	var req model.StatementLinkReq
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs()) == 0 {
		refuse(c, http.StatusBadRequest, "transactionIds is required")
		return
	}
	answerReconciliation(c)(h.Links.Link(c.Request.Context(), id, []string{c.Param("rowId")}, req.IDs()))
}

// Link links several rows and transactions at once: {rowIds, transactionIds}.
func (h StatementRowHandler) Link(c *gin.Context) {
	id, ok := statementID(c)
	if !ok {
		return
	}
	var req model.StatementLinksReq
	if err := c.ShouldBindJSON(&req); err != nil || len(req.RowIDs) == 0 || len(req.TransactionIDs) == 0 {
		refuse(c, http.StatusBadRequest, "rowIds and transactionIds are required")
		return
	}
	answerReconciliation(c)(h.Links.Link(c.Request.Context(), id, req.RowIDs, req.TransactionIDs))
}

// EditRow corrects a row read wrong: any of date, description, amount,
// direction.
func (h StatementRowHandler) EditRow(c *gin.Context) {
	var req model.StatementRowEditReq
	if id, ok := statementID(c); ok && bindJSON(c, &req) {
		answerReconciliation(c)(h.Editor.EditRow(c.Request.Context(), id, c.Param("rowId"), req))
	}
}

// RevertRow puts back what the statement was read as.
func (h StatementRowHandler) RevertRow(c *gin.Context) {
	if id, ok := statementID(c); ok {
		answerReconciliation(c)(h.Editor.RevertRow(c.Request.Context(), id, c.Param("rowId")))
	}
}

func (h StatementRowHandler) UnlinkRow(c *gin.Context) {
	if id, ok := statementID(c); ok {
		answerReconciliation(c)(h.Links.Unlink(c.Request.Context(), id, c.Param("rowId")))
	}
}

func (h StatementRowHandler) SetAside(c *gin.Context) {
	id, section, ok := statementSection(c)
	if !ok {
		return
	}
	var req model.StatementSetAsideReq
	txnID, ok := pathUUID(c, "transactionId", "invalid transaction id")
	if !ok || !bindJSON(c, &req) {
		return
	}
	answerReconciliation(c)(h.Editor.SetAside(c.Request.Context(), id, section, txnID, req.SetAside))
}

func (h StatementRowHandler) SetRowEMI(c *gin.Context) {
	var req model.StatementRowEMIReq
	if id, ok := statementID(c); ok && bindJSON(c, &req) {
		answerReconciliation(c)(h.Editor.SetRowEMI(c.Request.Context(), id, c.Param("rowId"), req.EMI))
	}
}

func (h StatementRowHandler) AddDifference(c *gin.Context) {
	var req model.StatementDifferenceReq
	if id, ok := statementID(c); ok && bindJSON(c, &req) {
		answerReconciliation(c)(h.Booking.AddDifference(c.Request.Context(), id, c.Param("rowId"), req))
	}
}

func (h StatementRowHandler) CreateMissing(c *gin.Context) {
	var req model.StatementCreateReq
	if id, ok := statementID(c); ok && bindJSON(c, &req) {
		res, err := h.Booking.CreateMissing(c.Request.Context(), id, req)
		answerStatement(c, http.StatusOK, res, err)
	}
}
