package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type AuditHandler struct{ Service *service.AuditService }

var auditErrors = errorMap{cases: []errorCase{
	{service.ErrHouseholdInput, 400, ""},
	{service.ErrInvalidMove, 400, "Invalid money move"},
	{service.ErrUndoDenied, 403, "Write access required"},
	{repository.ErrNotFound, 404, "Record not found"},
	{repository.ErrPersonUnavailable, 409, "Only unused automatic profiles can be linked to an available person. Refresh sharing and check the member’s history."},
	{repository.ErrUndoClosedAccount, 409, ""},
	{repository.ErrAuditConflict, 409, "This operation has changed or was already undone. Refresh history."},
}, fallback: "Could not complete budget operation"}

func auditResponse(c *gin.Context, data any, err error) {
	if errors.Is(err, service.ErrInvalidPeriod) {
		c.Status(400)
		return
	}
	auditErrors.answer(c, http.StatusOK, data, err)
}

func (h AuditHandler) Move(c *gin.Context) {
	var m service.MoneyMove
	if bindJSONAs(c, &m, "Invalid money move") {
		id, err := h.Service.Move(c.Request.Context(), m)
		auditResponse(c, gin.H{"operationId": id}, err)
	}
}

func (h AuditHandler) History(c *gin.Context) {
	if before, ok := queryUUID(c, "before", ""); ok {
		entries, err := h.Service.History(c.Request.Context(), before)
		auditResponse(c, entries, err)
	}
}

func (h AuditHandler) Preview(c *gin.Context) {
	if id, ok := pathUUID(c, "id", ""); ok {
		legs, err := h.Service.Preview(c.Request.Context(), id)
		auditResponse(c, legs, err)
	}
}

func (h AuditHandler) Undo(c *gin.Context) {
	var body struct {
		Versions map[uuid.UUID]int64 `json:"versions"`
	}
	if id, ok := pathUUID(c, "id", ""); ok && bindJSONAs(c, &body, "") {
		auditResponse(c, gin.H{"undone": true}, h.Service.Undo(c.Request.Context(), id, body.Versions))
	}
}

func (h AuditHandler) Plan(c *gin.Context) {
	var body struct {
		Revision *int64 `json:"revision"`
	}
	if c.Request.Method == http.MethodPost && (c.ShouldBindJSON(&body) != nil || body.Revision == nil) {
		c.Status(400)
		return
	}
	p, err := h.Service.Plan(c.Request.Context(), c.Param("month"), body.Revision)
	auditResponse(c, p, err)
}

func Checkpoint(s *service.CheckpointService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Version *int64 `json:"version"`
		}
		id, ok := pathUUID(c, "statement", "")
		if !ok {
			return
		}
		index, err := strconv.Atoi(c.Param("section"))
		if err != nil || index < 0 || (c.Request.Method == http.MethodPost && (c.ShouldBindJSON(&body) != nil || body.Version == nil)) {
			c.Status(400)
			return
		}
		result, err := s.Check(c.Request.Context(), id, index, body.Version)
		auditResponse(c, result, err)
	}
}

func (h AuditHandler) Transfer(c *gin.Context) {
	var body struct {
		Version *int64 `json:"version"`
	}
	id, ok := pathUUID(c, "id", "")
	if !ok {
		return
	}
	if c.Request.Method == http.MethodPost && (c.ShouldBindJSON(&body) != nil || body.Version == nil || *body.Version < 1) {
		c.Status(400)
		return
	}
	result, err := h.Service.Transfer(c.Request.Context(), id, body.Version)
	auditResponse(c, result, err)
}

func (h AuditHandler) TransferCandidates(c *gin.Context) {
	ctx := c.Request.Context()
	if c.Request.Method == http.MethodGet {
		pairs, err := h.Service.TransferCandidates(ctx)
		auditResponse(c, pairs, err)
		return
	}
	var req struct {
		Pair   model.HistoricalTransfer `json:"pair"`
		Action string                   `json:"action" binding:"required,oneof=link separate"`
	}
	if c.ShouldBindJSON(&req) != nil || req.Pair.Debit.ID == uuid.Nil || req.Pair.Credit.ID == uuid.Nil {
		c.Status(400)
		return
	}
	auditResponse(c, gin.H{"ok": true}, h.Service.ResolveTransfer(ctx, req.Pair, req.Action == "separate"))
}
