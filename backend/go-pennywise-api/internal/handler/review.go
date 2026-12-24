package handler

import (
	"errors"
	"net/http"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// CreateFromReview is POST /api/messages/:id/create with a ReviewChoice.
func (h *jobHandler) CreateFromReview(c *gin.Context) {
	id, ok := parseMessageID(c)
	if !ok {
		return
	}
	var choice service.ReviewChoice
	if err := c.ShouldBindJSON(&choice); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	if err := h.service.CreateFromReview(c.Request.Context(), id, choice); err != nil {
		writeReviewError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "queued"})
}

// ContinueMessage is POST /api/messages/:id/continue.
func (h *jobHandler) ContinueMessage(c *gin.Context) {
	id, ok := parseMessageID(c)
	if !ok {
		return
	}
	if err := h.service.ContinueMessage(c.Request.Context(), id); err != nil {
		writeReviewError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "queued"})
}

// SamePayment is POST /api/messages/:id/same.
func (h *jobHandler) SamePayment(c *gin.Context) {
	id, ok := parseMessageID(c)
	if !ok {
		return
	}
	if err := h.service.SamePayment(c.Request.Context(), id); err != nil {
		writeReviewError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "queued"})
}

// DismissMessage is POST /api/messages/:id/dismiss.
func (h *jobHandler) DismissMessage(c *gin.Context) {
	id, ok := parseMessageID(c)
	if !ok {
		return
	}
	if err := h.service.DismissMessage(c.Request.Context(), id); err != nil {
		writeReviewError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "dismissed"})
}

// Rerun is POST /api/messages/rerun with a RerunInput.
func (h *jobHandler) Rerun(c *gin.Context) {
	var in service.RerunInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	res, err := h.service.Rerun(c.Request.Context(), in)
	if err != nil {
		writeReviewError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func parseMessageID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid message id"})
		return uuid.Nil, false
	}
	return id, true
}

// writeReviewError gives the person the reason in words: these errors are
// written for them.
func writeReviewError(c *gin.Context, err error) {
	var e *errs.Error
	message := err.Error()
	if errors.As(err, &e) {
		message = e.Message
	}
	switch {
	case errs.HasCode(err, errs.CodeBudgetForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": message})
	case errs.HasCode(err, errs.CodeMailNotConfigured):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": message})
	case errs.HasCode(err, errs.CodeInvalidArgument):
		c.JSON(http.StatusBadRequest, gin.H{"error": message})
	case errs.HasCode(err, errs.CodeJobNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": message})
	case errs.HasCode(err, errs.CodeJobInvalidState):
		c.JSON(http.StatusConflict, gin.H{"error": message})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}
