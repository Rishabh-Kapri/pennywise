package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
)

type MonthReviews struct{ Service service.MonthReviews }

var monthErrors = errorMap{
	cases:    []errorCase{{service.ErrInvalidPeriod, http.StatusBadRequest, ""}},
	fallback: "could not load this month",
}

func (h MonthReviews) Get(c *gin.Context) {
	review, err := h.Service.Get(c.Request.Context(), c.Param("month"))
	monthErrors.answer(c, http.StatusOK, review, err)
}

func (h MonthReviews) Detail(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		detail, err := h.Service.Detail(c.Request.Context(), c.Param("month"), id)
		monthErrors.answer(c, http.StatusOK, detail, err)
	}
}

func (h MonthReviews) Reviewed(c *gin.Context) {
	err := h.Service.MarkReviewed(c.Request.Context(), c.Param("month"))
	monthErrors.answer(c, http.StatusOK, gin.H{"reviewed": true}, err)
}
