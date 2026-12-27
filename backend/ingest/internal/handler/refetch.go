package handler

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// Refetcher reads a delivered email again (service.RefetchService).
type Refetcher interface {
	File(ctx context.Context, budgetID uuid.UUID, req model.MailFileRequest) ([]byte, error)
	RefetchGmail(ctx context.Context, budgetID uuid.UUID, account, externalID string) (model.ReceivedMessage, error)
}

type refetchHandler struct {
	mailbox Refetcher
}

// Gmail is internal: only the API may resolve a stored Review job into a mailbox read.
func (h refetchHandler) Gmail(c *gin.Context) {
	ctx := c.Request.Context()
	if !utils.VerifiedInternalFromContext(ctx) {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	var req struct {
		Account    string `json:"account" binding:"required,max=320"`
		ExternalID string `json:"externalId" binding:"required,max=200"`
	}
	budgetID, ok := bindForBudget(c, &req)
	if !ok {
		return
	}
	msg, err := h.mailbox.RefetchGmail(ctx, budgetID, req.Account, req.ExternalID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, msg)
}

// GmailFile returns one file of an email. Only the API may ask, for cipher.
func (h refetchHandler) GmailFile(c *gin.Context) {
	if !utils.VerifiedInternalFromContext(c.Request.Context()) {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	var req model.MailFileRequest
	budgetID, ok := bindForBudget(c, &req)
	if !ok {
		return
	}
	data, err := h.mailbox.File(c.Request.Context(), budgetID, req)
	if err != nil {
		writeError(c, err)
		return
	}
	c.Data(http.StatusOK, "application/octet-stream", data)
}
