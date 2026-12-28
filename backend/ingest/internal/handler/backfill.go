package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/ingest/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// Backfiller imports older emails (service.BackfillService).
type Backfiller interface {
	BackfillCandidates(ctx context.Context, budgetID, connectionID uuid.UUID) ([]ports.InboundMessage, error)
	QueueBackfill(
		ctx context.Context, budgetID, connectionID uuid.UUID, externalIDs []string,
	) (job.EnqueueResult, error)
}

// BackfillCandidate is a recent email, without its body.
type BackfillCandidate struct {
	ExternalID string    `json:"externalId"`
	Sender     string    `json:"sender"`
	Subject    string    `json:"subject"`
	ReceivedAt time.Time `json:"receivedAt"`
}

// BackfillReq names the candidates to import.
type BackfillReq struct {
	ExternalIDs []string `json:"externalIds" binding:"required,min=1,dive,required,max=200"`
}

type backfillHandler struct {
	mailbox Backfiller
}

// Candidates lists a mailbox's recent emails, without bodies.
func (h backfillHandler) Candidates(c *gin.Context) {
	budgetID, connectionID, ok := connectionTarget(c)
	if !ok {
		return
	}
	messages, err := h.mailbox.BackfillCandidates(c.Request.Context(), budgetID, connectionID)
	if err != nil {
		writeError(c, err)
		return
	}
	candidates := make([]BackfillCandidate, 0, len(messages))
	for _, m := range messages {
		candidates = append(candidates, BackfillCandidate{
			ExternalID: m.ExternalID,
			Sender:     m.Sender,
			Subject:    m.Subject,
			ReceivedAt: m.ReceivedAt,
		})
	}
	c.JSON(http.StatusOK, candidates)
}

// Queue queues the import of the chosen emails. Replies 202 with the job.
func (h backfillHandler) Queue(c *gin.Context) {
	budgetID, connectionID, ok := connectionTarget(c)
	if !ok {
		return
	}
	var req BackfillReq
	if !bind(c, &req) {
		return
	}
	queued, err := h.mailbox.QueueBackfill(c.Request.Context(), budgetID, connectionID, req.ExternalIDs)
	replyQueued(c, queued, err)
}
