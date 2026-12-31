package websocket

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

type ConnectionHub interface {
	Register(budgetId uuid.UUID, userId uuid.UUID, conn *websocket.Conn) *Client
	UnregisterClient(client *Client)
	// DisconnectUser closes every socket userId holds on budgetId: they've
	// left the budget, so they must stop receiving its events.
	DisconnectUser(budgetId uuid.UUID, userId uuid.UUID)
	GetSocketSessions(budgetId uuid.UUID) map[*Client]bool
	// broadcast a budget event to all users, or only to UserID when it is set
	Broadcast(mesage sharedModel.Message, client *Client)
	// BroadcastAll sends an event with no data to every client of every budget.
	BroadcastAll(eventName string)
	// handleBroadcastMessages()
}

type connectionHub struct {
	mu sync.RWMutex
	// connections are scoped by budgetId, multiple users can listen to same budgetId
	connections map[uuid.UUID]map[*Client]bool // [budgetId][Client]bool
	rooms       map[string]map[*Client]bool
	// clientRooms are the chats each client follows: every one it subscribed to,
	// so an answer still being written arrives while another chat is open.
	clientRooms      map[*Client]map[string]bool
	broadcastChannel chan (sharedModel.Message)
}

func NewConnectionHub() ConnectionHub {
	return &connectionHub{
		connections:      make(map[uuid.UUID]map[*Client]bool),
		rooms:            make(map[string]map[*Client]bool),
		clientRooms:      make(map[*Client]map[string]bool),
		broadcastChannel: make(chan sharedModel.Message),
	}
}

func (r *connectionHub) agentRoomKey(budgetID string, userID string, streamID string, agentKey string) string {
	return fmt.Sprintf("%s:%s:%s/%s", budgetID, userID, agentKey, streamID)
}

// main broadcast message loop
// func (r *connectionHub) handleBroadcastMessages() {
// 	for {
//
// 		message := <-r.broadcastChannel
//
// 		r.mu.RLock()
// 		clients, ok := r.connections[message.BudgetID]
// 		r.mu.RUnlock()
// 		if ok {
// 			for c := range clients {
// 				// Don't echo message back to the sender
// 				// if c.UserId != message {
// 				c.Send <- message
// 				// }
// 			}
// 		}
// 	}
// }

func (r *connectionHub) Register(budgetId uuid.UUID, userId uuid.UUID, conn *websocket.Conn) *Client {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.connections[budgetId] == nil {
		r.connections[budgetId] = make(map[*Client]bool)
	}

	client := Client{
		UserID:   userId,
		BudgetID: budgetId,
		Conn:     conn,
		Send:     make(chan sharedModel.Message),
		Done:     make(chan any),
	}
	r.connections[budgetId][&client] = true

	logger.Logger(context.Background()).Info("new connection", "budgetId", budgetId, "userId", userId)
	return &client
}

func (r *connectionHub) leaveRoomsLocked(client *Client) {
	for roomID := range r.clientRooms[client] {
		delete(r.rooms[roomID], client)
		if len(r.rooms[roomID]) == 0 {
			delete(r.rooms, roomID)
		}
	}
	delete(r.clientRooms, client)
}

func (r *connectionHub) UnregisterClient(client *Client) {
	r.mu.Lock()
	defer r.mu.Unlock()

	logger.Logger(context.Background()).
		Info("unregister called for", "budgetId", client.BudgetID, "userId", client.UserID)

	clients, ok := r.connections[client.BudgetID]
	if !ok {
		return
	}
	if _, ok := clients[client]; !ok {
		return
	}

	r.leaveRoomsLocked(client)
	delete(clients, client)
	// goroutine/component that sends data to the channel owns closing the channel
	close(client.Send)
	_ = client.Conn.Close()

	// if no more clients, remove budgetId too
	if len(clients) == 0 {
		delete(r.connections, client.BudgetID)
	}
}

func (r *connectionHub) DisconnectUser(budgetId uuid.UUID, userId uuid.UUID) {
	r.mu.RLock()
	var mine []*Client
	for c := range r.connections[budgetId] {
		if c.UserID == userId {
			mine = append(mine, c)
		}
	}
	r.mu.RUnlock()
	for _, c := range mine {
		r.UnregisterClient(c)
	}
	if len(mine) > 0 {
		logger.Logger(context.Background()).Info("disconnected removed member",
			"budgetId", budgetId, "userId", userId, "sockets", len(mine))
	}
}

func (r *connectionHub) broadcastToRoom(roomID string, message sharedModel.Message) {
	r.mu.RLock()
	clients := snapshotClients(r.rooms[roomID])
	r.mu.RUnlock()
	for _, c := range clients {
		deliver(c, message, 0)
	}
}

// hintWait is how long one client can hold up an event that only prompts a
// reload. Clients don't poll, so one that misses an event is disconnected: it
// reloads what it shows when it connects again.
const hintWait = 100 * time.Millisecond

// snapshotClients copies the set so it can be walked without the lock.
func snapshotClients(clients map[*Client]bool) []*Client {
	out := make([]*Client, 0, len(clients))
	for c := range clients {
		out = append(out, c)
	}
	return out
}

// deliver sends message to c, waiting at most wait (0 means until it's taken).
// UnregisterClient closes Send, and a client can disconnect mid-broadcast, so a
// send on the closed channel is expected. False: the client didn't get it.
func deliver(c *Client, message sharedModel.Message, wait time.Duration) (sent bool) {
	defer func() { _ = recover() }()
	if wait == 0 {
		c.Send <- message
		return true
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case c.Send <- message:
		return true
	case <-timer.C:
		return false
	}
}

func (r *connectionHub) broadcastToBudget(budgetID string, message sharedModel.Message) {
	wait := time.Duration(0)
	switch message.EventName {
	case sharedModel.EventJobUpdate, sharedModel.EventAlertsUpdate,
		sharedModel.EventAgentRunEnded, sharedModel.EventResync:
		wait = hintWait
	}
	r.mu.RLock()
	clients := snapshotClients(r.connections[message.BudgetID])
	r.mu.RUnlock()
	for _, c := range clients {
		if message.UserID != nil && *message.UserID != c.UserID {
			continue
		}
		if !deliver(c, message, wait) {
			r.UnregisterClient(c)
		}
	}
}

func (r *connectionHub) BroadcastAll(eventName string) {
	r.mu.RLock()
	budgets := slices.Collect(maps.Keys(r.connections))
	r.mu.RUnlock()
	for _, budgetID := range budgets {
		r.broadcastToBudget(budgetID.String(), sharedModel.Message{EventName: eventName, BudgetID: budgetID})
	}
}

// broadcast a message to the users based on the message eventName
func (r *connectionHub) Broadcast(message sharedModel.Message, client *Client) {
	switch message.EventName {
	case sharedModel.EventAgentChatSubscribe:
		// this is a chat subscription event, client is needed
		if client == nil {
			return
		}
		if message.RoomID == nil {
			return
		}
		ctx := context.Background()
		log := logger.Logger(ctx)
		// get the mutex read lock
		var roomData struct {
			Kind     string `json:"kind"`
			StreamID string `json:"streamId"`
			BudgetID string `json:"budgetId"`
			UserID   string `json:"userId"`
			RoomID   string `json:"roomId"`
		}
		err := json.Unmarshal(message.Data, &roomData)
		if err != nil {
			logger.Logger(ctx).Error("error while unmarshalling room data", "error", err)
			return
		}
		log.Info("subscribing to", "room", roomData)

		if roomData.StreamID == "" || roomData.UserID == "" || roomData.BudgetID == "" {
			logger.Logger(ctx).Error("not enough data for the room stream subscribe", "data", roomData)
			return
		}

		if roomData.BudgetID != client.BudgetID.String() || roomData.UserID != client.UserID.String() {
			logger.Logger(ctx).Error("unauthorized user", "message", message)
			return
		}

		// valid payload
		roomID := r.agentRoomKey(message.BudgetID.String(), message.UserID.String(), roomData.StreamID, "chat")

		r.mu.Lock()
		defer r.mu.Unlock()

		// It may have disconnected meanwhile, and nothing would take it out again.
		if !r.connections[client.BudgetID][client] {
			return
		}
		roomClients, ok := r.rooms[roomID]
		if !ok || roomClients == nil {
			roomClients = make(map[*Client]bool)
			r.rooms[roomID] = roomClients
		}

		roomClients[client] = true
		if r.clientRooms[client] == nil {
			r.clientRooms[client] = make(map[string]bool)
		}
		r.clientRooms[client][roomID] = true
		log.Info("subscribed", "roomID", roomID, "roomClients", len(roomClients), "clientRooms", len(r.clientRooms[client]))

		return
	case "pennywise::agent::chat::stream":
		if message.RoomID == nil {
			return
		}
		r.broadcastToRoom(*message.RoomID, message)
		return
	default:
		r.broadcastToBudget(message.BudgetID.String(), message)
		return
	}
}

func (r *connectionHub) GetSocketSessions(budgetId uuid.UUID) map[*Client]bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	clients, ok := r.connections[budgetId]
	if ok {
		sessions := make(map[*Client]bool, len(clients))
		for client, connected := range clients {
			sessions[client] = connected
		}
		return sessions
	}
	return nil
}
