package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type CategoryHandler struct{ Service service.CategoryService }

func (h CategoryHandler) List(c *gin.Context) {
	categories, err := h.Service.GetAll(c.Request.Context())
	answer(c, http.StatusOK, categories, err, http.StatusInternalServerError)
}

func (h CategoryHandler) GetInflowBalance(c *gin.Context) {
	balance, err := h.Service.GetInflowBalance(c.Request.Context())
	answer(c, http.StatusOK, balance, err, http.StatusBadRequest)
}

func (h CategoryHandler) Create(c *gin.Context) {
	var body model.Category
	if !bindJSONOr(c, &body, http.StatusInternalServerError) {
		return
	}
	category, err := h.Service.Create(c.Request.Context(), body)
	answer(c, http.StatusCreated, category, err, http.StatusBadRequest)
}

func (h CategoryHandler) Search(c *gin.Context) {
	ctx := c.Request.Context()
	logger.Logger(ctx).Debug("category search", "name", c.Query("name"))
	categories, err := h.Service.Search(ctx, strings.TrimSpace(c.Query("name")))
	logger.Logger(ctx).Debug("category search result", "error", err)
	answer(c, http.StatusOK, categories, err, http.StatusBadRequest)
}

func (h CategoryHandler) GetById(c *gin.Context) {
	id, ok := pathIDOr500(c)
	if !ok {
		return
	}
	category, err := h.Service.GetById(c.Request.Context(), id)
	answer(c, http.StatusOK, category, err, http.StatusInternalServerError)
}

func (h CategoryHandler) Update(c *gin.Context) {
	var body model.Category
	id, ok := pathIDOr500(c)
	if !ok || !bindJSONOr(c, &body, http.StatusInternalServerError) {
		return
	}
	if err := h.Service.Update(c.Request.Context(), id, body); err != nil {
		errorMap{cases: []errorCase{{repository.ErrNotFound, http.StatusNotFound, ""}}}.write(c, err)
	}
}

func (h CategoryHandler) UpdateBudget(c *gin.Context) {
	ctx := c.Request.Context()
	id, ok := pathIDOr500(c)
	if !ok {
		return
	}
	month := c.Param("month")
	if month == "" {
		refuse(c, http.StatusBadRequest, "Month is needed")
		return
	}
	logger.Logger(ctx).Info("updating monthly budget", "categoryId", id, "month", month)
	var body model.MonthlyBudget
	if !bindJSON(c, &body) {
		return
	}
	if err := h.Service.UpdateMonthlyBudget(ctx, id, body.Budgeted, month); err != nil {
		errorMap{cases: []errorCase{
			{service.ErrInvalidMonth, http.StatusBadRequest, ""},
			{service.ErrCategoryNotBudgetable, http.StatusBadRequest, ""},
			{repository.ErrNotFound, http.StatusNotFound, "category not found"},
		}}.write(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h CategoryHandler) DeleteById(c *gin.Context) {
	id, ok := pathUUID(c, "id", "Error while parsing id")
	if !ok {
		return
	}
	err := h.Service.DeleteById(c.Request.Context(), id)
	errorMap{cases: []errorCase{
		{repository.ErrInUse, http.StatusConflict, "Ready to Assign can't be deleted"},
		{repository.ErrNotFound, http.StatusNotFound, ""},
	}}.answer(c, http.StatusOK, nil, err)
}

// maxCategoryTextLength bounds a category note or description; both are short
// free text, and an unbounded body is an easy way to bloat every budget fetch.
const maxCategoryTextLength = 2000

func (h CategoryHandler) UpdateDetails(c *gin.Context) {
	var body model.CategoryDetailsUpdate
	id, ok := pathUUID(c, "id", "invalid category id")
	if !ok || !bindJSON(c, &body) {
		return
	}
	if body.Note == nil && body.Description == nil {
		refuse(c, http.StatusBadRequest, "note or description is required")
		return
	}
	for _, field := range []*string{body.Note, body.Description} {
		trimInPlace(field)
		if field != nil && len(*field) > maxCategoryTextLength {
			refuse(c, http.StatusBadRequest, "text is too long")
			return
		}
	}
	err := h.Service.UpdateDetails(c.Request.Context(), id, body)
	categoryTextErrors.answer(c, http.StatusOK, body, err)
}

func (h CategoryHandler) SuggestDescription(c *gin.Context) {
	id, ok := pathUUID(c, "id", "invalid category id")
	if !ok {
		return
	}
	description, err := h.Service.SuggestDescription(c.Request.Context(), id)
	categoryTextErrors.answer(c, http.StatusOK, gin.H{"description": description}, err)
}

var categoryTextErrors = errorMap{cases: []errorCase{
	{service.ErrCategoryNotFound, http.StatusNotFound, ""},
	{service.ErrDescriptionUnavailable, http.StatusBadGateway, ""},
}}
