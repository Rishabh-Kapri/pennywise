package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type AccountHandler struct{ Service service.AccountService }

func (h AccountHandler) List(c *gin.Context) {
	accounts, err := h.Service.GetAll(c.Request.Context())
	answer(c, http.StatusOK, accounts, err, http.StatusInternalServerError)
}

func (h AccountHandler) Search(c *gin.Context) {
	accounts, err := h.Service.Search(c.Request.Context(), strings.TrimSpace(c.Query("name")))
	answer(c, http.StatusOK, accounts, err, http.StatusBadRequest)
}

func (h AccountHandler) Create(c *gin.Context) {
	var body model.Account
	if !bindJSONOr(c, &body, http.StatusInternalServerError) {
		return
	}
	account, err := h.Service.Create(c.Request.Context(), body)
	answer(c, http.StatusCreated, account, err, http.StatusBadRequest)
}

func (h AccountHandler) Update(c *gin.Context) {
	var body model.Account
	id, ok := pathUUID(c, "id", "invalid account id")
	if !ok || !bindJSON(c, &body) {
		return
	}
	updated, err := h.Service.Update(c.Request.Context(), id, body)
	errStatus := http.StatusBadRequest
	if errors.Is(err, service.ErrAccountNotEmpty) || errors.Is(err, service.ErrAccountState) {
		errStatus = http.StatusConflict
	}
	answer(c, http.StatusOK, updated, err, errStatus)
}

type LoanAccounts struct{ Service service.LoanAccounts }

func (h LoanAccounts) Create(c *gin.Context) {
	var in service.NewLoan
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": service.ErrInvalidLoan.Error()})
		return
	}
	result, err := h.Service.Create(c.Request.Context(), in)
	switch {
	case errors.Is(err, service.ErrLoanAlreadySaved):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusCreated, result)
	}
}
