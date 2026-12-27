package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type LoanMetadataHandler struct{ Service service.LoanMetadataService }

func (h LoanMetadataHandler) List(c *gin.Context) {
	loans, err := h.Service.GetAll(c.Request.Context())
	answer(c, http.StatusOK, loans, err, http.StatusInternalServerError)
}

func (h LoanMetadataHandler) GetByAccountId(c *gin.Context) {
	id, ok := pathUUID(c, "accountId", "invalid account ID")
	if !ok {
		return
	}
	loan, err := h.Service.GetByAccountId(c.Request.Context(), id)
	if err != nil {
		refuse(c, http.StatusNotFound, "loan metadata not found")
		return
	}
	c.JSON(http.StatusOK, loan)
}

func (h LoanMetadataHandler) Create(c *gin.Context) {
	var body model.LoanMetadata
	if !bindJSON(c, &body) {
		return
	}
	created, err := h.Service.Create(c.Request.Context(), body)
	loanMetadataErrors("the account must be a loan account in this budget, and the category in this budget").
		answer(c, http.StatusCreated, created, err)
}

func (h LoanMetadataHandler) Update(c *gin.Context) {
	ctx := c.Request.Context()
	id, ok := pathUUID(c, "accountId", "invalid account ID")
	if !ok {
		return
	}
	// PATCH: decode onto the stored row so fields the client leaves out keep
	// their values. The repo writes every column, and clients send only the
	// terms they edit; a blank loan_start_date empties the amortized history.
	existing, err := h.Service.GetByAccountId(ctx, id)
	if err != nil {
		refuse(c, http.StatusNotFound, "loan metadata not found")
		return
	}
	body := *existing
	if !bindJSON(c, &body) {
		return
	}
	updated, err := h.Service.Update(ctx, id, body)
	loanMetadataErrors("the category must be in this budget").answer(c, http.StatusOK, updated, err)
}

func (h LoanMetadataHandler) Delete(c *gin.Context) {
	id, ok := pathUUID(c, "accountId", "invalid account ID")
	if !ok {
		return
	}
	err := h.Service.Delete(c.Request.Context(), id)
	errorMap{cases: []errorCase{{repository.ErrNotFound, http.StatusNotFound, "loan metadata not found"}}}.
		answer(c, http.StatusOK, gin.H{"message": "loan metadata deleted"}, err)
}

func loanMetadataErrors(notFound string) errorMap {
	return errorMap{cases: []errorCase{
		{service.ErrInvalidLoanDates, http.StatusBadRequest, ""},
		{service.ErrInvalidLoanNumber, http.StatusBadRequest, ""},
		{repository.ErrNotFound, http.StatusBadRequest, notFound},
	}}
}
