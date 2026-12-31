package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/websocket"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	ws "github.com/gorilla/websocket"
)

type WebsocketService interface {
	Connect(ctx context.Context, w http.ResponseWriter, r *http.Request) error
	SendNotification(ctx context.Context, budgetId uuid.UUID, eventName string, data any) error
	// NotifyUser is SendNotification to one member only.
	NotifyUser(ctx context.Context, budgetID, userID uuid.UUID, eventName string, data any) error
	// Resync tells every client, whatever its budget, that updates were lost.
	Resync(ctx context.Context)
	GetSessions(ctx context.Context) WebsocketSessionsResponse
	SendTestEvent(ctx context.Context, eventName string, data any, roomID *string) error
}

type WebsocketSession struct {
	UserId   uuid.UUID `json:"userId"`
	BudgetId uuid.UUID `json:"budgetId"`
}

type WebsocketSessionsResponse struct {
	Count    int                `json:"count"`
	Sessions []WebsocketSession `json:"sessions"`
}

type websocketService struct {
	hub      websocket.ConnectionHub
	upgrader ws.Upgrader
}

// NewWebsocketService accepts upgrades from browsers on allowedOrigins (the
// CORS list), from clients that send no Origin, and from the Android app: React
// Native fills in the API's own address, which no browser page is served from.
// A page on any other site can't open a socket with a token it got hold of.
func NewWebsocketService(hub websocket.ConnectionHub, allowedOrigins []string) WebsocketService {
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		allowed[strings.TrimRight(o, "/")] = true
	}
	return &websocketService{
		hub: hub,
		upgrader: ws.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				origin := r.Header.Get("Origin")
				if origin == "" || allowed[origin] {
					return true
				}
				u, err := url.Parse(origin)
				return err == nil && strings.EqualFold(u.Host, r.Host)
			},
		},
	}
}

// tokenExpiry is when the socket's access token runs out. The middleware
// already checked the signature; this only reads the claim. Zero for a
// connection made with an API key.
func tokenExpiry(r *http.Request) time.Time {
	tok := r.URL.Query().Get("token")
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		tok = strings.TrimPrefix(h, "Bearer ")
	}
	if tok == "" {
		return time.Time{}
	}
	claims := jwt.MapClaims{}
	if _, _, err := jwt.NewParser().ParseUnverified(tok, claims); err != nil {
		return time.Time{}
	}
	exp, err := claims.GetExpirationTime()
	if err != nil || exp == nil {
		return time.Time{}
	}
	return exp.Time
}

func (s *websocketService) Connect(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	userId := utils.MustUserID(ctx)
	budgetId := utils.MustBudgetID(ctx)

	log := logger.Logger(ctx)

	expiresAt := tokenExpiry(r)
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Error("error while upgrading http -> ws", "error", err)
		return nil
	}
	client := s.hub.Register(budgetId, userId, conn)
	go client.Read(s.hub)
	go client.Write(s.hub)

	// Membership and token were checked once, at the upgrade. Close the
	// socket when the token runs out; the client reconnects with a new one,
	// which checks both again.
	if !expiresAt.IsZero() {
		time.AfterFunc(time.Until(expiresAt), func() { s.hub.UnregisterClient(client) })
	}

	return nil
}

func (s *websocketService) SendNotification(
	ctx context.Context,
	budgetId uuid.UUID,
	eventName string,
	data any,
) error {
	return s.notify(budgetId, nil, eventName, data)
}

func (s *websocketService) NotifyUser(_ context.Context, budgetID, userID uuid.UUID, eventName string, data any) error {
	return s.notify(budgetID, &userID, eventName, data)
}

func (s *websocketService) notify(budgetID uuid.UUID, userID *uuid.UUID, eventName string, data any) error {
	dataJSON, err := json.Marshal(data)
	if err != nil {
		return errs.Wrap(errs.CodeInternalError, "failed to marshal data for notification", err)
	}
	message := sharedModel.Message{
		EventName: eventName,
		Data:      dataJSON,
		BudgetID:  budgetID,
		UserID:    userID,
	}
	s.hub.Broadcast(message, nil)
	return nil
}

func (s *websocketService) Resync(ctx context.Context) {
	logger.Logger(ctx).Info("job updates may have been lost, telling clients to reload")
	s.hub.BroadcastAll(sharedModel.EventResync)
}

func (s *websocketService) GetSessions(ctx context.Context) WebsocketSessionsResponse {
	budgetId := utils.MustBudgetID(ctx)
	clients := s.hub.GetSocketSessions(budgetId)
	sessions := make([]WebsocketSession, 0, len(clients))

	for client, connected := range clients {
		if !connected {
			continue
		}
		sessions = append(sessions, WebsocketSession{
			UserId:   client.UserID,
			BudgetId: client.BudgetID,
		})
	}

	return WebsocketSessionsResponse{
		Count:    len(sessions),
		Sessions: sessions,
	}
}

func (s *websocketService) SendTestEvent(ctx context.Context, eventName string, data any, roomID *string) error {
	budgetId := utils.MustBudgetID(ctx)
	dataJSON, err := json.Marshal(data)
	if err != nil {
		return errs.Wrap(errs.CodeInternalError, "failed to marshal data for notification", err)
	}

	message := sharedModel.Message{
		EventName: eventName,
		Data:      dataJSON,
		BudgetID:  budgetId,
	}

	if roomID != nil {
		userID := utils.MustUserID(ctx)
		if resolvedRoomID := testEventRoomID(budgetId, userID, roomID); resolvedRoomID != nil {
			message.UserID = &userID
			message.RoomID = resolvedRoomID
		}
	}

	s.hub.Broadcast(message, nil)
	return nil
}

func testEventRoomID(budgetID uuid.UUID, userID uuid.UUID, roomID *string) *string {
	if roomID == nil {
		return nil
	}

	trimmedRoomID := strings.TrimSpace(*roomID)
	if trimmedRoomID == "" {
		return nil
	}

	roomSuffix := trimmedRoomID
	if roomParts := strings.SplitN(trimmedRoomID, ":", 3); len(roomParts) == 3 {
		roomSuffix = roomParts[2]
	}

	resolvedRoomID := fmt.Sprintf("%s:%s:%s", budgetID, userID, roomSuffix)
	return &resolvedRoomID
}
