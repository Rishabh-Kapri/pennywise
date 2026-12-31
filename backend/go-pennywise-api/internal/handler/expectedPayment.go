package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type ExpectedPayments struct{ Service service.ExpectedPayments }

var expectedErrors = errorMap{cases: []errorCase{
	{service.ErrInvalidExpected, 400, ""},
	{repository.ErrAuditConflict, 409, "This transaction already settles another expected payment"},
	{repository.ErrNotFound, 404, "Not found. A refund needs a purchase it doesn't exceed, and a match needs money that came in."},
}, fallback: "Could not update expected payments", logOther: true}

// List returns every expected payment, or those of ?transactionId=.
func (h ExpectedPayments) List(c *gin.Context) {
	if transaction, ok := queryUUID(c, "transactionId", "invalid transaction id"); ok {
		list, err := h.Service.List(c.Request.Context(), transaction)
		expectedErrors.answer(c, 200, list, err)
	}
}

func (h ExpectedPayments) Candidates(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		list, err := h.Service.Candidates(c.Request.Context(), id)
		expectedErrors.answer(c, 200, list, err)
	}
}

func (h ExpectedPayments) Create(c *gin.Context) {
	var in model.ExpectedPaymentInput
	if bindJSONAs(c, &in, "Invalid expected payment") {
		id, err := h.Service.Create(c.Request.Context(), in)
		expectedErrors.answer(c, 200, gin.H{"id": id}, err)
	}
}

func (h ExpectedPayments) Update(c *gin.Context) {
	var in model.ExpectedPaymentInput
	if id, ok := pathID(c, "id"); ok && bindJSONAs(c, &in, "Invalid expected payment") {
		expectedErrors.answer(c, 200, gin.H{"id": id}, h.Service.Update(c.Request.Context(), id, in))
	}
}

func (h ExpectedPayments) Delete(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		expectedErrors.answer(c, 200, gin.H{"id": id}, h.Service.Delete(c.Request.Context(), id))
	}
}

// Match links a posted credit. ?useCategory=true also moves the credit to the
// purchase's category, and &category= says which one when it was split.
func (h ExpectedPayments) Match(c *gin.Context) {
	id, transaction, ok := idAndTransaction(c)
	if !ok {
		return
	}
	if part, ok := queryUUID(c, "category", "That isn't a category"); ok {
		err := h.Service.Match(c.Request.Context(), id, transaction, c.Query("useCategory") == "true", part)
		expectedErrors.answer(c, 200, gin.H{"id": id}, err)
	}
}

// Refuse says a suggested credit isn't this one.
func (h ExpectedPayments) Refuse(c *gin.Context) {
	if id, transaction, ok := idAndTransaction(c); ok {
		expectedErrors.answer(c, 200, gin.H{"id": id}, h.Service.Refuse(c.Request.Context(), id, transaction))
	}
}

func (h ExpectedPayments) Unmatch(c *gin.Context) {
	if id, transaction, ok := idAndTransaction(c); ok {
		expectedErrors.answer(c, 200, gin.H{"id": id}, h.Service.Unmatch(c.Request.Context(), id, transaction))
	}
}

// Undo takes back a match or a refusal, as if nobody had answered.
func (h ExpectedPayments) Undo(c *gin.Context) {
	if id, transaction, ok := idAndTransaction(c); ok {
		expectedErrors.answer(c, 200, gin.H{"id": id}, h.Service.Undo(c.Request.Context(), id, transaction))
	}
}

// Notices lists the refunds shops announced that wait for an answer.
func (h ExpectedPayments) Notices(c *gin.Context) {
	list, err := h.Service.Notices(c.Request.Context())
	expectedErrors.answer(c, 200, list, err)
}

// AcceptNotice expects an announced refund, of {"transactionId"} or of nothing known.
func (h ExpectedPayments) AcceptNotice(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var in struct {
		TransactionID *uuid.UUID `json:"transactionId"`
	}
	if !bindJSONAs(c, &in, "Invalid purchase") {
		return
	}
	expected, err := h.Service.AcceptNotice(c.Request.Context(), id, in.TransactionID)
	expectedErrors.answer(c, 200, gin.H{"id": expected}, err)
}

func (h ExpectedPayments) DismissNotice(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		expectedErrors.answer(c, 200, gin.H{"id": id}, h.Service.DismissNotice(c.Request.Context(), id))
	}
}
