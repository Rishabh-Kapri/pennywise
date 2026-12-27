package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/ingest/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/ingest/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// APIMessageReq is one message posted directly by a client.
type APIMessageReq struct {
	// ExternalID is the client's own ID for the message. Sending the same ID
	// again is a no-op, so retries are safe.
	ExternalID string `json:"externalId" binding:"omitempty,max=200"`
	Sender     string `json:"sender"     binding:"required,max=320"`
	Subject    string `json:"subject"    binding:"max=998"`
	Body       string `json:"body"       binding:"required"`
	// ReceivedAt is when the message arrived at the client. Required when
	// ExternalID is empty: the dedupe ID is then derived from the content
	// and this time.
	ReceivedAt *time.Time `json:"receivedAt"`
}

// SmsMessageReq is one SMS forwarded by the Android app. The app may catch a
// message live and import it from the inbox later, so anything saying how it
// arrived must stay out of the dedupe ID.
type SmsMessageReq struct {
	DeviceID   string    `json:"deviceId" binding:"omitempty,max=100,ascii"`
	Sender     string    `json:"sender"     binding:"required,max=320"`
	Body       string    `json:"body"       binding:"required"`
	ReceivedAt time.Time `json:"receivedAt" binding:"required"`
}

type messageHandler struct {
	ingest service.IngestService
}

// Ingest queues a message posted by a client. Replies 202 with the queued jobs.
func (h messageHandler) Ingest(c *gin.Context) {
	var req APIMessageReq
	budgetID, ok := bindForBudget(c, &req)
	if !ok {
		return
	}
	if req.ExternalID == "" && req.ReceivedAt == nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "send externalId or receivedAt, so a retried request isn't counted twice",
		})
		return
	}
	receivedAt := time.Now()
	if req.ReceivedAt != nil {
		receivedAt = *req.ReceivedAt
	}
	h.accept(c, budgetID, ports.InboundMessage{
		Source:     model.MessageSourceAPI,
		Provider:   ports.ProviderAPI,
		ExternalID: req.ExternalID,
		Sender:     req.Sender,
		Subject:    req.Subject,
		Body:       req.Body,
		ReceivedAt: receivedAt.UTC(),
	})
}

// Sms queues an SMS from the Android app. Replies 202 with the queued jobs.
func (h messageHandler) Sms(c *gin.Context) {
	var req SmsMessageReq
	budgetID, ok := bindForBudget(c, &req)
	if !ok {
		return
	}
	user, err := utils.UserIDFromContext(c.Request.Context())
	if err != nil || user == uuid.Nil {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	h.accept(c, budgetID, ports.InboundMessage{
		SMSOrigin:  &model.SMSOrigin{UserID: user, DeviceID: req.DeviceID},
		Source:     model.MessageSourceSMS,
		Provider:   ports.ProviderAndroid,
		Sender:     req.Sender,
		Body:       req.Body,
		ReceivedAt: req.ReceivedAt.UTC(),
	})
}

func (h messageHandler) accept(c *gin.Context, budgetID uuid.UUID, msg ports.InboundMessage) {
	accepted, err := h.ingest.Accept(c.Request.Context(), []uuid.UUID{budgetID}, msg)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, accepted)
}
