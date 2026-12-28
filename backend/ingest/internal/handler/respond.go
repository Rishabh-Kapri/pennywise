package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// maxRequestBytes caps one request. Bank alerts are a few KB; this leaves
// room for HTML emails without letting a client stream megabytes in.
const maxRequestBytes = 256 << 10

// The helpers below answer the request themselves when they return false.

// bind reads the JSON body into req, at most maxRequestBytes of it.
func bind(c *gin.Context, req any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBytes)
	if err := c.ShouldBindJSON(req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return false
	}
	return true
}

// budget reads the budget BudgetIdMiddleware put on the request.
func budget(c *gin.Context) (uuid.UUID, bool) {
	budgetID, err := utils.BudgetIDFromContext(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing budget"})
		return uuid.Nil, false
	}
	return budgetID, true
}

func bindForBudget(c *gin.Context, req any) (uuid.UUID, bool) {
	if !bind(c, req) {
		return uuid.Nil, false
	}
	return budget(c)
}

// connectionTarget reads the budget and connection a /connections/:id route is for.
func connectionTarget(c *gin.Context) (budgetID, connectionID uuid.UUID, ok bool) {
	if budgetID, ok = budget(c); !ok {
		return uuid.Nil, uuid.Nil, false
	}
	connectionID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid connection id"})
		return uuid.Nil, uuid.Nil, false
	}
	return budgetID, connectionID, true
}

// replyQueued answers with the queued job, or with err.
func replyQueued(c *gin.Context, queued job.EnqueueResult, err error) {
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"jobId": queued.JobID})
}

// writeError maps service errors to HTTP statuses.
func writeError(c *gin.Context, err error) {
	switch {
	case errs.HasCode(err, errs.CodeIngestInvalidMessage), errs.HasCode(err, errs.CodeJobInvalidOption):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errs.HasCode(err, errs.CodeMailNoRefreshToken):
		c.JSON(http.StatusConflict, gin.H{"error": "google didn't return a long-lived token"})
	case errs.HasCode(err, errs.CodeMailAuthFailed):
		c.JSON(http.StatusBadRequest, gin.H{"error": "google refused this sign-in code"})
	case errs.HasCode(err, errs.CodeMailRequestFailed):
		logger.Logger(c.Request.Context()).Error("mail provider request failed", "err", err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "the mail provider refused the request"})
	case errs.HasCode(err, errs.CodeMailNotConfigured), errs.HasCode(err, errs.CodeAdapterNotConfigured):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "mail connections are not set up"})
	case errs.HasCode(err, errs.CodeConnectionNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "no such mailbox on this budget"})
	case errs.HasCode(err, errs.CodeIngestQueueUnavailable):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "ingestion is not available right now"})
	default:
		logger.Logger(c.Request.Context()).Error("ingest failed", "err", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not accept message"})
	}
}
