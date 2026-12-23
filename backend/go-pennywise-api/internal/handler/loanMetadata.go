package handler

import (
	"errors"
	"net/http"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	utils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type LoanMetadataHandler interface {
	List(c *gin.Context)
	GetByAccountId(c *gin.Context)
	Create(c *gin.Context)
	Update(c *gin.Context)
	Delete(c *gin.Context)
}

type loanMetadataHandler struct {
	service service.LoanMetadataService
}

func NewLoanMetadataHandler(service service.LoanMetadataService) LoanMetadataHandler {
	return &loanMetadataHandler{service: service}
}

func (h *loanMetadataHandler) List(c *gin.Context) {
	ctx := c.Request.Context()
	utils.MustBudgetID(ctx)

	loans, err := h.service.GetAll(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, loans)
}

func (h *loanMetadataHandler) GetByAccountId(c *gin.Context) {
	ctx := c.Request.Context()
	utils.MustBudgetID(ctx)

	accountId, err := uuid.Parse(c.Param("accountId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid account ID"})
		return
	}

	loan, err := h.service.GetByAccountId(ctx, accountId)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "loan metadata not found"})
		return
	}
	c.JSON(http.StatusOK, loan)
}

func (h *loanMetadataHandler) Create(c *gin.Context) {
	ctx := c.Request.Context()
	utils.MustBudgetID(ctx)

	var body model.LoanMetadata
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	created, err := h.service.Create(ctx, body)
	if errors.Is(err, service.ErrInvalidLoanDates) || errors.Is(err, service.ErrInvalidLoanNumber) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if errors.Is(err, repository.ErrNotFound) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "the account must be a loan account in this budget, and the category in this budget"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, created)
}

func (h *loanMetadataHandler) Update(c *gin.Context) {
	ctx := c.Request.Context()
	utils.MustBudgetID(ctx)

	accountId, err := uuid.Parse(c.Param("accountId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid account ID"})
		return
	}

	// PATCH: decode onto the stored row so fields the client leaves out keep
	// their values. The repo writes every column, and clients send only the
	// terms they edit; a blank loan_start_date empties the amortized history.
	existing, err := h.service.GetByAccountId(ctx, accountId)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "loan metadata not found"})
		return
	}
	body := *existing
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updated, err := h.service.Update(ctx, accountId, body)
	if errors.Is(err, service.ErrInvalidLoanDates) || errors.Is(err, service.ErrInvalidLoanNumber) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if errors.Is(err, repository.ErrNotFound) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "the category must be in this budget"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (h *loanMetadataHandler) Delete(c *gin.Context) {
	ctx := c.Request.Context()
	utils.MustBudgetID(ctx)

	accountId, err := uuid.Parse(c.Param("accountId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid account ID"})
		return
	}

	err = h.service.Delete(ctx, accountId)
	if errors.Is(err, repository.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "loan metadata not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "loan metadata deleted"})
}
