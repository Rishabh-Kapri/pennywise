package handler

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
)

// jobStatuses are the status filters the Jobs screen sends.
var jobStatuses = map[string]bool{
	"": true, "queued": true, "running": true, "retrying": true,
	"succeeded": true, "dead": true, "cancelled": true,
}

type jobQueries interface {
	List(ctx context.Context, input service.JobListInput) (service.JobList, error)
	Get(ctx context.Context, id uuid.UUID) (service.JobDetail, error)
}

type jobActions interface {
	Retry(ctx context.Context, id uuid.UUID) error
	Cancel(ctx context.Context, id uuid.UUID) error
	RetryFailed(ctx context.Context, errorCode string) (int, error)
	RunAgain(ctx context.Context, id uuid.UUID) error
	Continue(ctx context.Context, id uuid.UUID) error
	Dismiss(ctx context.Context, id uuid.UUID) error
}

type JobHandler struct {
	Queries jobQueries
	Actions jobActions
}

func (h JobHandler) List(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	offset, _ := strconv.Atoi(c.Query("offset"))
	input := service.JobListInput{
		Status:    c.Query("status"),
		Type:      c.Query("type"),
		Queue:     c.Query("queue"),
		ErrorCode: c.Query("errorCode"),
		Limit:     limit,
		Offset:    max(offset, 0),
	}
	if !jobStatuses[input.Status] {
		refuse(c, http.StatusBadRequest, "invalid status")
		return
	}
	var ok bool
	if input.JobID, ok = queryUUID(c, "jobId", "invalid job id"); !ok {
		return
	}
	if raw := c.Query("since"); raw != "" {
		since, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			refuse(c, http.StatusBadRequest, "invalid since")
			return
		}
		input.Since = &since
	}
	list, err := h.Queries.List(c.Request.Context(), input)
	answer(c, http.StatusOK, list, err, http.StatusInternalServerError)
}

func (h JobHandler) Get(c *gin.Context) {
	if id, ok := pathUUID(c, "id", "invalid job id"); ok {
		detail, err := h.Queries.Get(c.Request.Context(), id)
		answerJob(c, detail, err)
	}
}

func (h JobHandler) Retry(c *gin.Context)    { onJob(c, h.Actions.Retry, "queued") }
func (h JobHandler) Cancel(c *gin.Context)   { onJob(c, h.Actions.Cancel, "cancelled") }
func (h JobHandler) Continue(c *gin.Context) { onJob(c, h.Actions.Continue, "queued") }
func (h JobHandler) Dismiss(c *gin.Context)  { onJob(c, h.Actions.Dismiss, "dismissed") }

// RunAgain explains what must change before the message can run again.
func (h JobHandler) RunAgain(c *gin.Context) {
	if id, ok := pathUUID(c, "id", "invalid job id"); ok {
		answerReview(c, gin.H{"status": "queued"}, h.Actions.RunAgain(c.Request.Context(), id))
	}
}

func (h JobHandler) RetryFailed(c *gin.Context) {
	var body struct {
		ErrorCode string `json:"errorCode" binding:"required,max=100"`
	}
	if bindJSONAs(c, &body, "invalid error code") {
		retried, err := h.Actions.RetryFailed(c.Request.Context(), body.ErrorCode)
		answerJob(c, gin.H{"retried": retried}, err)
	}
}

// onJob runs an action on the job in the path and answers the status it leaves it in.
func onJob(c *gin.Context, action func(context.Context, uuid.UUID) error, status string) {
	if id, ok := pathUUID(c, "id", "invalid job id"); ok {
		answerJob(c, gin.H{"status": status}, action(c.Request.Context(), id))
	}
}

func answerJob(c *gin.Context, body any, err error) {
	switch {
	case errs.HasCode(err, errs.CodeJobNotFound):
		refuse(c, http.StatusNotFound, "job not found")
	case errs.HasCode(err, errs.CodeJobInvalidState):
		refuse(c, http.StatusConflict, "the job is no longer in a state that allows this")
	default:
		answer(c, http.StatusOK, body, err, http.StatusInternalServerError)
	}
}
