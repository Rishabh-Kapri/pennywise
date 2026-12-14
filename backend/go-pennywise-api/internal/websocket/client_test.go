package websocket

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

// dialPair starts a server that registers every connection on budgetID as a
// new user, and returns the hub and a dial function.
func dialPair(t *testing.T, budgetID uuid.UUID) (ConnectionHub, func(userID uuid.UUID) *websocket.Conn) {
	t.Helper()
	hub := NewConnectionHub()
	up := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		c := hub.Register(budgetID, uuid.MustParse(r.URL.Query().Get("user")), conn)
		go c.Read(hub)
		go c.Write(hub)
	}))
	t.Cleanup(srv.Close)
	dial := func(userID uuid.UUID) *websocket.Conn {
		url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/?user=" + userID.String()
		conn, _, err := websocket.DefaultDialer.Dial(url, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		return conn
	}
	return hub, dial
}

func waitForSessions(t *testing.T, hub ConnectionHub, budgetID uuid.UUID, n int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for len(hub.GetSocketSessions(budgetID)) != n {
		if time.Now().After(deadline) {
			t.Fatalf("sessions = %d, want %d", len(hub.GetSocketSessions(budgetID)), n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestClientFramesAreNotRebroadcast(t *testing.T) {
	budgetID := uuid.New()
	hub, dial := dialPair(t, budgetID)
	viewer, other := dial(uuid.New()), dial(uuid.New())
	waitForSessions(t, hub, budgetID, 2)

	fake := sharedModel.Message{EventName: sharedModel.EventJobUpdate, Data: json.RawMessage(`{}`)}
	if err := viewer.WriteJSON(fake); err != nil {
		t.Fatal(err)
	}
	stream := "x"
	if err := viewer.WriteJSON(sharedModel.Message{EventName: "pennywise::agent::chat::stream", RoomID: &stream}); err != nil {
		t.Fatal(err)
	}

	_ = other.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	var got sharedModel.Message
	if err := other.ReadJSON(&got); err == nil {
		t.Fatalf("a client's frame reached another client: %+v", got)
	}
}

func TestDisconnectUserClosesOnlyTheirSockets(t *testing.T) {
	budgetID := uuid.New()
	removed, stays := uuid.New(), uuid.New()
	hub, dial := dialPair(t, budgetID)
	gone, kept := dial(removed), dial(stays)
	waitForSessions(t, hub, budgetID, 2)

	hub.DisconnectUser(budgetID, removed)
	waitForSessions(t, hub, budgetID, 1)

	_ = gone.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err := gone.ReadMessage(); err == nil {
		t.Fatal("removed member's socket is still open")
	}
	for c := range hub.GetSocketSessions(budgetID) {
		if c.UserID != stays {
			t.Fatalf("wrong socket left open: %s", c.UserID)
		}
	}
	_ = kept
}
