package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

func (h LoanLinks) Settle(c *gin.Context) {
	var settlement model.LoanSettlement
	id, ok := pathUUID(c, "accountId", "Invalid settlement")
	if !ok || !bindJSONAs(c, &settlement, "Invalid settlement") {
		return
	}
	settlement.AccountID = id
	err := h.Service.Settle(c.Request.Context(), settlement)
	errorMap{cases: []errorCase{
		{service.ErrInvalidSettlement, 400, ""},
		{repository.ErrAuditConflict, 409, "Can't settle on this date. Check for payments after it, and pause any recurring payment to this loan."},
	}, fallback: "Could not settle the loan"}.answer(c, 200, gin.H{"saved": true}, err)
}

func (h LoanLinks) Reopen(c *gin.Context) {
	if id, ok := pathUUID(c, "accountId", "invalid account ID"); ok {
		err := h.Service.Reopen(c.Request.Context(), id)
		errorMap{cases: []errorCase{
			{repository.ErrAuditConflict, 409, "This loan can't be reopened, because a loan it shared payments with has been linked again since."},
		}, fallback: "Could not reopen the loan"}.answer(c, 200, gin.H{"saved": true}, err)
	}
}
