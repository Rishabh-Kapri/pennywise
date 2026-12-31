package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type PayeeHandler struct{ Service service.PayeeService }

var payeeErrors = errorMap{cases: []errorCase{
	{service.ErrPayeeNotFound, http.StatusNotFound, ""},
	{service.ErrTransferPayee, http.StatusBadRequest, ""},
	{service.ErrStartingBalancePayee, http.StatusBadRequest, ""},
	{service.ErrInvalidPayeeMerge, http.StatusBadRequest, ""},
	{service.ErrPayeeNameRequired, http.StatusBadRequest, ""},
	{service.ErrPayeeInUse, http.StatusConflict, ""},
}}

func (h PayeeHandler) List(c *gin.Context) {
	payees, err := h.Service.GetAll(c.Request.Context())
	answer(c, http.StatusOK, payees, err, http.StatusInternalServerError)
}

func (h PayeeHandler) Search(c *gin.Context) {
	payees, err := h.Service.Search(c.Request.Context(), strings.TrimSpace(c.Query("name")))
	answer(c, http.StatusOK, payees, err, http.StatusInternalServerError)
}

func (h PayeeHandler) Create(c *gin.Context) {
	var body model.Payee
	if !bindJSONOr(c, &body, http.StatusInternalServerError) {
		return
	}
	payee, err := h.Service.Create(c.Request.Context(), body)
	answer(c, http.StatusCreated, payee, err, http.StatusBadRequest)
}

func (h PayeeHandler) GetById(c *gin.Context) {
	id, ok := pathUUID(c, "id", "Error while parsing id")
	if !ok {
		return
	}
	payee, err := h.Service.GetById(c.Request.Context(), id)
	errorMap{fallback: "Error while getting payee"}.answer(c, http.StatusOK, payee, err)
}

func (h PayeeHandler) Update(c *gin.Context) {
	var body model.Payee
	id, ok := pathIDOr500(c)
	if !ok || !bindJSON(c, &body) {
		return
	}
	err := h.Service.Update(c.Request.Context(), id, body)
	payeeErrors.answer(c, http.StatusOK, gin.H{"message": "Payee updated"}, err)
}

func (h PayeeHandler) DeleteById(c *gin.Context) {
	id, ok := pathUUID(c, "id", "Error while parsing id")
	if !ok {
		return
	}
	err := h.Service.DeleteById(c.Request.Context(), id)
	payeeErrors.answer(c, http.StatusOK, gin.H{"message": "Payee deleted"}, err)
}

func (h PayeeHandler) Stats(c *gin.Context) {
	stats, err := h.Service.GetStats(c.Request.Context())
	answer(c, http.StatusOK, stats, err, http.StatusInternalServerError)
}

func (h PayeeHandler) Merge(c *gin.Context) {
	var body model.PayeeMergeRequest
	if !bindJSON(c, &body) {
		return
	}
	result, err := h.Service.Merge(c.Request.Context(), body)
	payeeErrors.answer(c, http.StatusOK, result, err)
}
