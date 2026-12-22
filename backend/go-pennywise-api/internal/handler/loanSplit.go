package handler

import (
	"errors"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/gin-gonic/gin"
)

type LoanLinks struct{ Service service.LoanLinks }

func (h LoanLinks) List(c *gin.Context) {
	links, err := h.Service.List(c.Request.Context())
	if err != nil {
		c.JSON(500, gin.H{"error": "Could not load linked loans"})
		return
	}
	c.JSON(200, links)
}
func (h LoanLinks) Save(c *gin.Context) {
	var split model.LoanSplit
	if c.ShouldBindJSON(&split) != nil {
		c.JSON(400, gin.H{"error": "Invalid loan split"})
		return
	}
	err := h.Service.Save(c.Request.Context(), split)
	switch {
	case errors.Is(err, service.ErrInvalidSplit):
		c.JSON(400, gin.H{"error": err.Error()})
	case errors.Is(err, repository.ErrAuditConflict):
		c.JSON(409, gin.H{"error": "Refresh and check the loans, start dates and payment total."})
	case err != nil:
		c.JSON(500, gin.H{"error": "Could not save loan split"})
	default:
		c.JSON(200, gin.H{"saved": true})
	}
}
