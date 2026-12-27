package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type LoanPrepayments struct{ Service service.LoanPrepayments }

func (h LoanPrepayments) Postings(c *gin.Context) {
	if id, ok := pathUUID(c, "accountId", "invalid account ID"); ok {
		postings, err := h.Service.Postings(c.Request.Context(), id)
		errorMap{fallback: "Could not load loan payments"}.answer(c, 200, postings, err)
	}
}

func (h LoanPrepayments) Quote(c *gin.Context) {
	if id, ok := pathUUID(c, "accountId", "invalid account ID"); ok {
		quote, err := h.Service.Quote(c.Request.Context(), id, c.Query("on"))
		errorMap{cases: []errorCase{
			{service.ErrInvalidPrepayment, 400, "Choose a loan and a valid date"},
		}, fallback: "Could not calculate the loan balance"}.answer(c, 200, quote, err)
	}
}

func (h LoanPrepayments) Save(c *gin.Context) {
	var p model.LoanPrepayment
	account, payment, ok := prepaymentIDs(c)
	if !ok || !bindJSONAs(c, &p, "Invalid prepayment") {
		return
	}
	p.AccountID, p.PaymentID = account, payment
	err := h.Service.Save(c.Request.Context(), p)
	errorMap{cases: []errorCase{
		{service.ErrInvalidPrepayment, 400, ""},
		{repository.ErrAuditConflict, 409, "Refresh, then check the payment, its amount and the new EMI's date."},
	}, fallback: "Could not save the prepayment"}.answer(c, 200, gin.H{"saved": true}, err)
}

func (h LoanPrepayments) Remove(c *gin.Context) {
	if account, payment, ok := prepaymentIDs(c); ok {
		err := h.Service.Remove(c.Request.Context(), account, payment)
		errorMap{cases: []errorCase{
			{repository.ErrNotFound, 404, "This payment isn't marked as a prepayment."},
		}, fallback: "Could not remove the prepayment"}.answer(c, 200, gin.H{"saved": true}, err)
	}
}

func prepaymentIDs(c *gin.Context) (account, payment uuid.UUID, ok bool) {
	if account, ok = pathUUID(c, "accountId", "Invalid prepayment"); ok {
		payment, ok = pathUUID(c, "paymentId", "Invalid prepayment")
	}
	return account, payment, ok
}
