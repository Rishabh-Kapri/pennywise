package handler

import (
	"cmp"
	"context"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/ingest/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// SyncRequester queues mailbox syncs (service.SyncRequests).
type SyncRequester interface {
	SyncNow(ctx context.Context, budgetID, connectionID uuid.UUID) (job.EnqueueResult, error)
	Test(ctx context.Context, budgetID uuid.UUID, provider, account string) (job.EnqueueResult, error)
}

// TestMailboxReq names the mailbox to sync, as a provider push would.
type TestMailboxReq struct {
	Provider string `json:"provider" binding:"max=50"` // default gmail
	Account  string `json:"account"  binding:"required,max=320"`
}

type syncHandler struct {
	mailbox SyncRequester
}

// SyncNow queues a sync of a mailbox now. Replies 202 with the job.
func (h syncHandler) SyncNow(c *gin.Context) {
	budgetID, connectionID, ok := connectionTarget(c)
	if !ok {
		return
	}
	queued, err := h.mailbox.SyncNow(c.Request.Context(), budgetID, connectionID)
	replyQueued(c, queued, err)
}

// Test queues a mailbox.changed job for one of the budget's mailboxes, as a
// provider push would. Replies 202 with the job.
func (h syncHandler) Test(c *gin.Context) {
	var req TestMailboxReq
	budgetID, ok := bindForBudget(c, &req)
	if !ok {
		return
	}
	provider := cmp.Or(req.Provider, ports.ProviderGmail)
	queued, err := h.mailbox.Test(c.Request.Context(), budgetID, provider, req.Account)
	replyQueued(c, queued, err)
}
