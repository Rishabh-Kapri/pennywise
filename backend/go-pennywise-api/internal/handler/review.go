package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
)

type messageReview interface {
	CreateFromReview(ctx context.Context, messageID uuid.UUID, choice service.ReviewChoice) error
	SamePayment(ctx context.Context, messageID uuid.UUID) error
	ContinueMessage(ctx context.Context, messageID uuid.UUID) error
	DismissMessage(ctx context.Context, messageID uuid.UUID) error
}

type messageRerun interface {
	Rerun(ctx context.Context, in service.RerunInput) (service.RerunResult, error)
}

// ReviewHandler acts on the messages in Review.
type ReviewHandler struct {
	Review messageReview
	Reruns messageRerun
}

// CreateFromReview is POST /api/messages/:id/create with a ReviewChoice.
func (h ReviewHandler) CreateFromReview(c *gin.Context) {
	var choice service.ReviewChoice
	if id, ok := pathUUID(c, "id", "invalid message id"); ok && bindJSONAs(c, &choice, "invalid body") {
		answerReview(c, gin.H{"status": "queued"}, h.Review.CreateFromReview(c.Request.Context(), id, choice))
	}
}

// ContinueMessage is POST /api/messages/:id/continue.
func (h ReviewHandler) ContinueMessage(c *gin.Context) {
	if id, ok := pathUUID(c, "id", "invalid message id"); ok {
		answerReview(c, gin.H{"status": "queued"}, h.Review.ContinueMessage(c.Request.Context(), id))
	}
}

// SamePayment is POST /api/messages/:id/same.
func (h ReviewHandler) SamePayment(c *gin.Context) {
	if id, ok := pathUUID(c, "id", "invalid message id"); ok {
		answerReview(c, gin.H{"status": "queued"}, h.Review.SamePayment(c.Request.Context(), id))
	}
}

// DismissMessage is POST /api/messages/:id/dismiss.
func (h ReviewHandler) DismissMessage(c *gin.Context) {
	if id, ok := pathUUID(c, "id", "invalid message id"); ok {
		answerReview(c, gin.H{"status": "dismissed"}, h.Review.DismissMessage(c.Request.Context(), id))
	}
}

// Rerun is POST /api/messages/rerun with a RerunInput.
func (h ReviewHandler) Rerun(c *gin.Context) {
	var in service.RerunInput
	if bindJSONAs(c, &in, "invalid body") {
		res, err := h.Reruns.Rerun(c.Request.Context(), in)
		answerReview(c, res, err)
	}
}

// answerReview gives the person the reason in words: these errors are
// written for them.
func answerReview(c *gin.Context, body any, err error) {
	if err == nil {
		c.JSON(http.StatusOK, body)
		return
	}
	for _, known := range []struct {
		code   errs.Code
		status int
	}{
		{errs.CodeBudgetForbidden, http.StatusForbidden},
		{errs.CodeMailNotConfigured, http.StatusServiceUnavailable},
		{errs.CodeInvalidArgument, http.StatusBadRequest},
		{errs.CodeJobNotFound, http.StatusNotFound},
		{errs.CodeJobInvalidState, http.StatusConflict},
	} {
		if e, ok := errors.AsType[*errs.Error](err); ok && errs.HasCode(err, known.code) {
			refuse(c, known.status, e.Message)
			return
		}
	}
	fail(c, http.StatusInternalServerError, err)
}
