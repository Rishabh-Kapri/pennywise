package handler

import (
	"errors"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type LoanLinks struct{ Service service.LoanLinks }

func (h LoanLinks) List(c *gin.Context) {
	links, err := h.Service.List(c.Request.Context())
	if err != nil {
		c.JSON(500, gin.H{"error": "Could not load linked loans"})
		return
	}
	c.JSON(200, links)
}
func (h LoanLinks) Save(c *gin.Context) {
	var split model.LoanSplit
	if c.ShouldBindJSON(&split) != nil {
		c.JSON(400, gin.H{"error": "Invalid loan split"})
		return
	}
	err := h.Service.Save(c.Request.Context(), split)
	switch {
	case errors.Is(err, service.ErrInvalidSplit):
		c.JSON(400, gin.H{"error": err.Error()})
	case errors.Is(err, repository.ErrAuditConflict):
		c.JSON(409, gin.H{"error": "Refresh and check the loans, start dates and payment total."})
	case err != nil:
		c.JSON(500, gin.H{"error": "Could not save loan split"})
	default:
		c.JSON(200, gin.H{"saved": true})
	}
}

// Review saves the confirmed splits of payments that matched no EMI total.
func (h LoanLinks) Review(c *gin.Context) {
	var body struct {
		Revision  int64                `json:"revision"`
		Decisions []model.LoanDecision `json:"decisions"`
	}
	if c.ShouldBindJSON(&body) != nil {
		c.JSON(400, gin.H{"error": "Invalid loan split"})
		return
	}
	err := h.Service.Review(c.Request.Context(), body.Revision, body.Decisions)
	switch {
	case errors.Is(err, service.ErrInvalidSplit):
		c.JSON(400, gin.H{"error": "Each split must add up to its payment."})
	case errors.Is(err, repository.ErrAuditConflict):
		c.JSON(409, gin.H{"error": "These payments changed. Refresh and try again."})
	case err != nil:
		c.JSON(500, gin.H{"error": "Could not save the splits"})
	default:
		c.JSON(200, gin.H{"saved": true})
	}
}

func (h LoanLinks) Checks(c *gin.Context) {
	id, err := uuid.Parse(c.Param("accountId"))
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid account ID"})
		return
	}
	checks, err := h.Service.Checks(c.Request.Context(), id)
	if err != nil {
		c.JSON(500, gin.H{"error": "Could not load lender balances"})
		return
	}
	c.JSON(200, checks)
}

// SaveCheck stores the lender's balance on a date. A missing outstanding removes it.
func (h LoanLinks) SaveCheck(c *gin.Context) {
	id, err := uuid.Parse(c.Param("accountId"))
	var body struct {
		AsOf        string   `json:"asOf"`
		Outstanding *float64 `json:"outstanding"`
	}
	if err != nil || c.ShouldBindJSON(&body) != nil {
		c.JSON(400, gin.H{"error": "Invalid lender balance"})
		return
	}
	err = h.Service.SaveCheck(c.Request.Context(), id, body.AsOf, body.Outstanding)
	switch {
	case errors.Is(err, service.ErrInvalidSplit), errors.Is(err, repository.ErrNotFound):
		c.JSON(400, gin.H{"error": "Use a date between the loan's start and today, and a balance of 0 or more."})
	case err != nil:
		c.JSON(500, gin.H{"error": "Could not save the lender balance"})
	default:
		c.JSON(200, gin.H{"saved": true})
	}
}
