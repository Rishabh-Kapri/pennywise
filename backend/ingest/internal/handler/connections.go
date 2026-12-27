package handler

import (
	"cmp"
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/ingest/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// Connections manages a budget's mailboxes (service.ConnectionService).
type Connections interface {
	Connect(
		ctx context.Context, budgetID uuid.UUID, provider string, grant ports.ConsentGrant,
	) (*model.MailConnection, error)
	ListConnections(ctx context.Context, budgetID uuid.UUID) ([]model.MailConnection, error)
	SetPaused(ctx context.Context, budgetID, connectionID uuid.UUID, paused bool) (*model.MailConnection, error)
	Disconnect(ctx context.Context, budgetID, connectionID uuid.UUID) error
}

// ConnectMailboxReq carries the one-time code from the consent screen. The
// Android app also sends the redirect URI and PKCE verifier it used.
type ConnectMailboxReq struct {
	Provider     string `json:"provider"     binding:"max=50"` // default gmail
	Code         string `json:"code"         binding:"required,max=4096"`
	RedirectURI  string `json:"redirectUri"  binding:"max=2048"`
	CodeVerifier string `json:"codeVerifier" binding:"max=256"`
}

// ConnectionView is a mail connection without its credentials.
type ConnectionView struct {
	ID         uuid.UUID                  `json:"id"`
	Provider   string                     `json:"provider"`
	Account    string                     `json:"account"`
	Status     model.MailConnectionStatus `json:"status"`
	LastSyncAt *time.Time                 `json:"lastSyncAt,omitempty"`
	LastError  string                     `json:"lastError,omitempty"`
	PausedAt   *time.Time                 `json:"pausedAt,omitempty"`
}

func connectionView(conn model.MailConnection) ConnectionView {
	return ConnectionView{
		ID:         conn.ID,
		Provider:   conn.Provider,
		Account:    conn.Account,
		Status:     conn.Status,
		LastSyncAt: conn.LastSyncAt,
		LastError:  conn.LastError,
		PausedAt:   conn.PausedAt,
	}
}

// UpdateConnectionReq pauses or resumes a mailbox.
type UpdateConnectionReq struct {
	Paused *bool `json:"paused" binding:"required"`
}

type connectionHandler struct {
	mailbox Connections
}

// Connect connects the mailbox behind a consent code to the budget.
func (h connectionHandler) Connect(c *gin.Context) {
	var req ConnectMailboxReq
	budgetID, ok := bindForBudget(c, &req)
	if !ok {
		return
	}
	provider := cmp.Or(req.Provider, ports.ProviderGmail)
	grant := ports.ConsentGrant{Code: req.Code, RedirectURI: req.RedirectURI, CodeVerifier: req.CodeVerifier}
	conn, err := h.mailbox.Connect(c.Request.Context(), budgetID, provider, grant)
	replyConnection(c, http.StatusCreated, conn, err)
}

// Update pauses or resumes a mailbox.
func (h connectionHandler) Update(c *gin.Context) {
	budgetID, connectionID, ok := connectionTarget(c)
	if !ok {
		return
	}
	var req UpdateConnectionReq
	if !bind(c, &req) {
		return
	}
	conn, err := h.mailbox.SetPaused(c.Request.Context(), budgetID, connectionID, *req.Paused)
	replyConnection(c, http.StatusOK, conn, err)
}

// Disconnect removes a mailbox from the budget. Replies 204.
func (h connectionHandler) Disconnect(c *gin.Context) {
	budgetID, connectionID, ok := connectionTarget(c)
	if !ok {
		return
	}
	if err := h.mailbox.Disconnect(c.Request.Context(), budgetID, connectionID); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// List lists the budget's mailboxes.
func (h connectionHandler) List(c *gin.Context) {
	budgetID, ok := budget(c)
	if !ok {
		return
	}
	connections, err := h.mailbox.ListConnections(c.Request.Context(), budgetID)
	if err != nil {
		writeError(c, err)
		return
	}
	views := make([]ConnectionView, 0, len(connections))
	for _, conn := range connections {
		views = append(views, connectionView(conn))
	}
	c.JSON(http.StatusOK, views)
}

func replyConnection(c *gin.Context, status int, conn *model.MailConnection, err error) {
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(status, connectionView(*conn))
}
