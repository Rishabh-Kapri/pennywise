package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type LoanLinks struct{ Service service.LoanLinks }

func (h LoanLinks) List(c *gin.Context) {
	links, err := h.Service.List(c.Request.Context())
	errorMap{fallback: "Could not load linked loans"}.answer(c, 200, links, err)
}

func (h LoanLinks) Save(c *gin.Context) {
	var split model.LoanSplit
	if !bindJSONAs(c, &split, "Invalid loan split") {
		return
	}
	err := h.Service.Save(c.Request.Context(), split)
	errorMap{cases: []errorCase{
		{service.ErrInvalidSplit, 400, ""},
		{repository.ErrAuditConflict, 409, "Refresh and check the loans, start dates and payment total."},
	}, fallback: "Could not save loan split"}.answer(c, 200, gin.H{"saved": true}, err)
}

// Review saves the confirmed splits of payments that matched no EMI total.
func (h LoanLinks) Review(c *gin.Context) {
	var body struct {
		Revision  int64                `json:"revision"`
		Decisions []model.LoanDecision `json:"decisions"`
	}
	if !bindJSONAs(c, &body, "Invalid loan split") {
		return
	}
	err := h.Service.Review(c.Request.Context(), body.Revision, body.Decisions)
	errorMap{cases: []errorCase{
		{service.ErrInvalidSplit, 400, "Each split must add up to its payment."},
		{repository.ErrAuditConflict, 409, "These payments changed. Refresh and try again."},
	}, fallback: "Could not save the splits"}.answer(c, 200, gin.H{"saved": true}, err)
}

func (h LoanLinks) Checks(c *gin.Context) {
	if id, ok := pathUUID(c, "accountId", "invalid account ID"); ok {
		checks, err := h.Service.Checks(c.Request.Context(), id)
		errorMap{fallback: "Could not load lender balances"}.answer(c, 200, checks, err)
	}
}

// SaveCheck stores the lender's balance on a date. A missing outstanding removes it.
func (h LoanLinks) SaveCheck(c *gin.Context) {
	var body struct {
		AsOf        string   `json:"asOf"`
		Outstanding *float64 `json:"outstanding"`
	}
	id, ok := pathUUID(c, "accountId", "Invalid lender balance")
	if !ok || !bindJSONAs(c, &body, "Invalid lender balance") {
		return
	}
	err := h.Service.SaveCheck(c.Request.Context(), id, body.AsOf, body.Outstanding)
	const invalid = "Use a date between the loan's start and today, and a balance of 0 or more."
	errorMap{cases: []errorCase{
		{service.ErrInvalidSplit, 400, invalid},
		{repository.ErrNotFound, 400, invalid},
	}, fallback: "Could not save the lender balance"}.answer(c, 200, gin.H{"saved": true}, err)
}
