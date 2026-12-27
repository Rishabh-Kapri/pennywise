package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type LearningHandler struct{ Service *service.LearningBackfill }

// Status reports how many of the budget's predictions have taught the
// pipeline, so the UI can show whether a backfill is worth running.
func (h LearningHandler) Status(c *gin.Context) {
	stats, err := h.Service.Status(c.Request.Context())
	answer(c, http.StatusOK, stats, err, http.StatusInternalServerError)
}

// Backfill kicks off learning over past predictions that never taught
// the pipeline. Returns as soon as the work is queued -- it runs in the
// background because every item costs two LLM round-trips and a page of them
// runs well past the proxy's request timeout. Poll Status for progress.
func (h LearningHandler) Backfill(c *gin.Context) {
	var body model.LearningBackfillRequest
	// An empty body is the common case: backfill the next page with defaults.
	if c.Request.ContentLength > 0 && !bindJSON(c, &body) {
		return
	}
	result, err := h.Service.Start(c.Request.Context(), body)
	// Nothing queued answers 200: either a run is already in flight or there is
	// nothing left to learn. Both are fine, neither started work.
	status := http.StatusOK
	if err == nil && result.Started {
		status = http.StatusAccepted
	}
	answer(c, status, result, err, http.StatusInternalServerError)
}
