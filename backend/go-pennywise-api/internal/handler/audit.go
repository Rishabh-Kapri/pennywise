package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type AuditHandler struct{ s *service.AuditService }

func NewAuditHandler(s *service.AuditService) *AuditHandler { return &AuditHandler{s} }

func auditResponse(c *gin.Context, data any, err error) {
	switch {
	case err == nil:
		c.JSON(http.StatusOK, data)
	case errors.Is(err, service.ErrHouseholdInput):
		c.JSON(400, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrInvalidPeriod):
		c.Status(400)
	case errors.Is(err, service.ErrInvalidMove):
		c.JSON(400, gin.H{"error": "Invalid money move"})
	case errors.Is(err, service.ErrUndoDenied):
		c.JSON(403, gin.H{"error": "Write access required"})
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(404, gin.H{"error": "Record not found"})
	case errors.Is(err, repository.ErrPersonUnavailable):
		c.JSON(409, gin.H{"error": "Only unused automatic profiles can be linked to an available person. Refresh sharing and check the member’s history."})
	case errors.Is(err, repository.ErrAuditConflict):
		c.JSON(409, gin.H{"error": "This operation has changed or was already undone. Refresh history."})
	default:
		c.JSON(500, gin.H{"error": "Could not complete budget operation"})
	}
}

func (h *AuditHandler) Move(c *gin.Context) {
	var m service.MoneyMove
	if c.ShouldBindJSON(&m) != nil {
		auditResponse(c, nil, service.ErrInvalidMove)
		return
	}
	id, err := h.s.Move(c.Request.Context(), m)
	auditResponse(c, gin.H{"operationId": id}, err)
}

func (h *AuditHandler) History(c *gin.Context) {
	var before *uuid.UUID
	if v := c.Query("before"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			c.Status(400)
			return
		}
		before = &id
	}
	entries, err := h.s.History(c.Request.Context(), before)
	auditResponse(c, entries, err)
}

func (h *AuditHandler) Preview(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.Status(400)
		return
	}
	legs, err := h.s.Preview(c.Request.Context(), id)
	auditResponse(c, legs, err)
}

func (h *AuditHandler) Undo(c *gin.Context) {
	var body struct {
		Versions map[uuid.UUID]int64 `json:"versions"`
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || c.ShouldBindJSON(&body) != nil {
		c.Status(400)
		return
	}
	err = h.s.Undo(c.Request.Context(), id, body.Versions)
	auditResponse(c, gin.H{"undone": err == nil}, err)
}

func (h *AuditHandler) Plan(c *gin.Context) {
	var body struct {
		Revision *int64 `json:"revision"`
	}
	if c.Request.Method == http.MethodPost && (c.ShouldBindJSON(&body) != nil || body.Revision == nil) {
		c.Status(400)
		return
	}
	p, err := h.s.Plan(c.Request.Context(), c.Param("month"), body.Revision)
	auditResponse(c, p, err)
}

func Checkpoint(s *service.CheckpointService) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := uuid.Parse(c.Param("statement"))
		index, e := strconv.Atoi(c.Param("section"))
		var body struct {
			Version *int64 `json:"version"`
		}
		if err != nil || e != nil || index < 0 || (c.Request.Method == http.MethodPost && (c.ShouldBindJSON(&body) != nil || body.Version == nil)) {
			c.Status(400)
			return
		}
		result, err := s.Check(c.Request.Context(), id, index, body.Version)
		auditResponse(c, result, err)
	}
}

func (h *AuditHandler) Transfer(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	var body struct {
		Version *int64 `json:"version"`
	}
	if err != nil || (c.Request.Method == http.MethodPost && (c.ShouldBindJSON(&body) != nil || body.Version == nil || *body.Version < 1)) {
		c.Status(http.StatusBadRequest)
		return
	}
	result, err := h.s.Transfer(c.Request.Context(), id, body.Version)
	auditResponse(c, result, err)
}

func (h *AuditHandler) TransferCandidates(c *gin.Context) {
	ctx := c.Request.Context()
	if c.Request.Method == http.MethodGet {
		pairs, err := h.s.TransferCandidates(ctx)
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
	auditResponse(c, gin.H{"ok": true}, h.s.ResolveTransfer(ctx, req.Pair, req.Action == "separate"))
}
