package handler

import (
	"errors"
	"net/http"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/gin-gonic/gin"
)

type MonthReviews struct{ Service service.MonthReviews }

func (h MonthReviews) Get(c *gin.Context) {
	review, err := h.Service.Get(c.Request.Context(), c.Param("month"))
	monthAnswer(c, review, err)
}

func (h MonthReviews) Detail(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		detail, err := h.Service.Detail(c.Request.Context(), c.Param("month"), id)
		monthAnswer(c, detail, err)
	}
}

func (h MonthReviews) Reviewed(c *gin.Context) {
	monthAnswer(c, gin.H{"reviewed": true}, h.Service.MarkReviewed(c.Request.Context(), c.Param("month")))
}

func monthAnswer(c *gin.Context, body any, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidPeriod):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load this month"})
	default:
		c.JSON(http.StatusOK, body)
	}
}
