package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

type WebsocketHandler struct{ Service service.WebsocketService }

type websocketTestEventRequest struct {
	EventName string  `json:"eventName" binding:"required"`
	Data      any     `json:"data"`
	RoomID    *string `json:"roomId,omitempty"`
}

func (h WebsocketHandler) Connect(c *gin.Context) {
	h.Service.Connect(c.Request.Context(), c.Writer, c.Request)
}

func (h WebsocketHandler) GetSessions(c *gin.Context) {
	c.JSON(http.StatusOK, h.Service.GetSessions(c.Request.Context()))
}

// SendTestEvent handles POST /ws/test-event, for verified internal callers
// only: any event it sends reaches every socket on the budget.
func (h WebsocketHandler) SendTestEvent(c *gin.Context) {
	ctx := c.Request.Context()
	if !utils.VerifiedInternalFromContext(ctx) {
		refuse(c, http.StatusForbidden, "internal callers only")
		return
	}
	var req websocketTestEventRequest
	if bindJSON(c, &req) {
		err := h.Service.SendTestEvent(ctx, req.EventName, req.Data, req.RoomID)
		answer(c, http.StatusAccepted, gin.H{"status": "sent"}, err, http.StatusInternalServerError)
	}
}
