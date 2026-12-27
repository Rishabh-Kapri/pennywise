package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
)

type MailConnectionHandler struct {
	Service service.MailConnectionService
}

func (h MailConnectionHandler) List(c *gin.Context) {
	connections, err := h.Service.List(c.Request.Context())
	answerMail(c, http.StatusOK, connections, err)
}

// connectMailRequest is a Google consent code. The Android app also sends the
// redirect URI and PKCE verifier it used; the web popup sends neither.
type connectMailRequest struct {
	Code         string `json:"code"         binding:"required,max=4096"`
	RedirectURI  string `json:"redirectUri"  binding:"max=2048"`
	CodeVerifier string `json:"codeVerifier" binding:"max=256"`
}

func (h MailConnectionHandler) Connect(c *gin.Context) {
	var req connectMailRequest
	if bindJSONAs(c, &req, "code is required") {
		connection, err := h.Service.Connect(c.Request.Context(), service.MailConsent(req))
		answerMail(c, http.StatusCreated, connection, err)
	}
}

func (h MailConnectionHandler) Update(c *gin.Context) {
	var req struct {
		Paused *bool `json:"paused" binding:"required"`
	}
	if id, ok := connectionID(c); ok && bindJSONAs(c, &req, "paused is required") {
		connection, err := h.Service.SetPaused(c.Request.Context(), id, *req.Paused)
		answerMail(c, http.StatusOK, connection, err)
	}
}

func (h MailConnectionHandler) Disconnect(c *gin.Context) {
	if id, ok := connectionID(c); ok {
		answerMail(c, http.StatusNoContent, nil, h.Service.Disconnect(c.Request.Context(), id))
	}
}

func (h MailConnectionHandler) Sync(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		queued, err := h.Service.Sync(c.Request.Context(), id)
		answerMail(c, http.StatusAccepted, queued, err)
	}
}

func (h MailConnectionHandler) BackfillCandidates(c *gin.Context) {
	if id, ok := connectionID(c); ok {
		candidates, err := h.Service.BackfillCandidates(c.Request.Context(), id)
		if candidates == nil {
			candidates = []service.BackfillCandidate{}
		}
		answerMail(c, http.StatusOK, candidates, err)
	}
}

func (h MailConnectionHandler) Backfill(c *gin.Context) {
	var req struct {
		ExternalIDs []string `json:"externalIds" binding:"required,min=1,max=2000"`
	}
	if id, ok := connectionID(c); ok && bindJSONAs(c, &req, "choose at least one email") {
		result, err := h.Service.Backfill(c.Request.Context(), id, req.ExternalIDs)
		answerMail(c, http.StatusAccepted, result, err)
	}
}

func connectionID(c *gin.Context) (uuid.UUID, bool) {
	return pathUUID(c, "id", "invalid connection id")
}

func answerMail(c *gin.Context, status int, body any, err error) {
	if err != nil {
		writeMailConnectionError(c, err)
		return
	}
	send(c, status, body)
}

// writeMailConnectionError answers in words a user can act on; ingest's own
// message names internal URLs.
func writeMailConnectionError(c *gin.Context, err error) {
	status := errs.StatusOf(err)
	switch {
	case status == http.StatusNotFound:
		refuse(c, status, "That mailbox isn't connected to this budget.")
	case status == http.StatusConflict:
		refuse(c, status, "Google didn't give long-term access. Remove Pennywise at "+
			"myaccount.google.com/permissions, then connect again.")
	case status == http.StatusBadRequest:
		refuse(c, status, "Google refused this sign-in. Please try again.")
	case status == http.StatusBadGateway:
		refuse(c, status, "Gmail was connected, but Google wouldn't start watching it. Please try again.")
	case errs.HasCode(err, errs.CodeMailNotConfigured), status == http.StatusServiceUnavailable:
		refuse(c, http.StatusServiceUnavailable, "Email sync isn't set up on this server.")
	default:
		logger.Logger(c.Request.Context()).Error("mail connection failed", "error", err)
		refuse(c, http.StatusBadGateway, "Couldn't reach the mail service. Please try again.")
	}
}
