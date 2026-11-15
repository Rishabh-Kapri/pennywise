package handler

import (
	"net/http"
	"strconv"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// jobStatuses are the status filters the Jobs screen sends.
var jobStatuses = map[string]bool{
	"": true, "queued": true, "running": true, "retrying": true,
	"succeeded": true, "dead": true, "cancelled": true,
}

type JobHandler struct {
	service service.JobService
}

func NewJobHandler(service service.JobService) *JobHandler {
	return &JobHandler{service: service}
}

func (h *JobHandler) List(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "0"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	input := service.JobListInput{
		Status:    c.Query("status"),
		Type:      c.Query("type"),
		Queue:     c.Query("queue"),
		ErrorCode: c.Query("errorCode"),
		Limit:     limit,
		Offset:    max(offset, 0),
	}
	if !jobStatuses[input.Status] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid status"})
		return
	}
	if raw := c.Query("jobId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid job id"})
			return
		}
		input.JobID = &id
	}
	if raw := c.Query("since"); raw != "" {
		since, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid since"})
			return
		}
		input.Since = &since
	}

	list, err := h.service.List(c.Request.Context(), input)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, list)
}

func (h *JobHandler) Get(c *gin.Context) {
	id, ok := parseJobID(c)
	if !ok {
		return
	}
	detail, err := h.service.Get(c.Request.Context(), id)
	if err != nil {
		writeJobError(c, err)
		return
	}
	c.JSON(http.StatusOK, detail)
}

func (h *JobHandler) Retry(c *gin.Context) {
	id, ok := parseJobID(c)
	if !ok {
		return
	}
	if err := h.service.Retry(c.Request.Context(), id); err != nil {
		writeJobError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "queued"})
}

func (h *JobHandler) Cancel(c *gin.Context) {
	id, ok := parseJobID(c)
	if !ok {
		return
	}
	if err := h.service.Cancel(c.Request.Context(), id); err != nil {
		writeJobError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "cancelled"})
}

type retryFailedRequest struct {
	ErrorCode string `json:"errorCode" binding:"required,max=100"`
}

func (h *JobHandler) RetryFailed(c *gin.Context) {
	var body retryFailedRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid error code"})
		return
	}
	retried, err := h.service.RetryFailed(c.Request.Context(), body.ErrorCode)
	if err != nil {
		writeJobError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"retried": retried})
}

func (h *JobHandler) RunAgain(c *gin.Context) {
	id, ok := parseJobID(c)
	if !ok {
		return
	}
	if err := h.service.RunAgain(c.Request.Context(), id); err != nil {
		writeJobError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "queued"})
}

func (h *JobHandler) Continue(c *gin.Context) {
	id, ok := parseJobID(c)
	if !ok {
		return
	}
	if err := h.service.Continue(c.Request.Context(), id); err != nil {
		writeJobError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "queued"})
}

func (h *JobHandler) Dismiss(c *gin.Context) {
	id, ok := parseJobID(c)
	if !ok {
		return
	}
	if err := h.service.Dismiss(c.Request.Context(), id); err != nil {
		writeJobError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "dismissed"})
}

func parseJobID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid job id"})
		return uuid.Nil, false
	}
	return id, true
}

func writeJobError(c *gin.Context, err error) {
	switch {
	case errs.HasCode(err, errs.CodeJobNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "job not found"})
	case errs.HasCode(err, errs.CodeJobInvalidState):
		c.JSON(http.StatusConflict, gin.H{"error": "the job is no longer in a state that allows this"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

func (h *JobHandler) Routes(r gin.IRouter) {
	r.GET("/jobs", h.List)
	r.GET("/jobs/:id", h.Get)
	r.POST("/jobs/retry-failed", h.RetryFailed)
	r.POST("/jobs/:id/run-again", h.RunAgain)
	r.POST("/jobs/:id/continue", h.Continue)
	r.POST("/jobs/:id/dismiss", h.Dismiss)
	r.POST("/jobs/:id/retry", h.Retry)
	r.POST("/jobs/:id/cancel", h.Cancel)

	// By message (inbound_messages id), for Review.
	r.POST("/messages/rerun", h.Rerun)
	r.POST("/messages/:id/create", h.CreateFromReview)
	r.POST("/messages/:id/continue", h.ContinueMessage)
	r.POST("/messages/:id/dismiss", h.DismissMessage)
}
