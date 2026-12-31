package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

type InboundMessageHandler struct {
	Service *service.InboundMessageService
	Access  *service.DocumentAccessPolicy
}

// List is GET /api/messages?status=needs_review&limit=50. Status defaults to
// needs_review: the messages waiting for the user.
func (h InboundMessageHandler) List(c *gin.Context) {
	status := model.InboundMessageStatus(c.DefaultQuery("status", string(model.InboundMessageNeedsReview)))
	limit, _ := strconv.Atoi(c.Query("limit"))
	list, err := h.Service.List(c.Request.Context(), status, limit)
	errStatus := http.StatusInternalServerError
	if errs.HasCode(err, errs.CodeInvalidArgument) {
		errStatus = http.StatusBadRequest
	}
	answer(c, http.StatusOK, list, err, errStatus)
}

// Waiting is GET /api/messages/waiting: the messages parked for the user,
// without their text. Cipher asks it for a member, who sees what they would in
// the app. The other message routes show a service nothing.
func (h InboundMessageHandler) Waiting(c *gin.Context) {
	ctx := c.Request.Context()
	if utils.VerifiedInternalFromContext(ctx) {
		user, err := utils.UserIDFromContext(ctx)
		if err == nil {
			ctx, err = h.Access.As(ctx, user)
		}
		if err != nil {
			answer(c, http.StatusOK, nil, err, http.StatusInternalServerError)
			return
		}
	}
	list, err := h.Service.Waiting(ctx)
	answer(c, http.StatusOK, list, err, http.StatusInternalServerError)
}
