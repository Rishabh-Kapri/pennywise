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
	"github.com/stretchr/testify/require"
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
		require.NoError(t, err)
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
	require.NoError(t, viewer.WriteJSON(fake))
	stream := "x"
	require.NoError(t, viewer.WriteJSON(sharedModel.Message{EventName: "pennywise::agent::chat::stream", RoomID: &stream}))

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

func TestBroadcastAllReachesEveryBudget(t *testing.T) {
	budgetID := uuid.New()
	hub, dial := dialPair(t, budgetID)
	conn := dial(uuid.New())
	waitForSessions(t, hub, budgetID, 1)

	hub.BroadcastAll(sharedModel.EventResync)

	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	var got sharedModel.Message
	require.NoError(t, conn.ReadJSON(&got))
	require.Equal(t, sharedModel.EventResync, got.EventName)
	require.Equal(t, budgetID, got.BudgetID)
}

// Clients don't poll, so one that can't keep up has to reconnect, which is
// when it reloads.
func TestClientThatMissesAnUpdateIsDisconnected(t *testing.T) {
	budgetID := uuid.New()
	hub := NewConnectionHub()
	up := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if conn, err := up.Upgrade(w, r, nil); err == nil {
			hub.Register(budgetID, uuid.New(), conn) // no Write loop: stuck
		}
	}))
	t.Cleanup(srv.Close)
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	require.NoError(t, err)
	t.Cleanup(func() { conn.Close() })
	waitForSessions(t, hub, budgetID, 1)

	hub.Broadcast(sharedModel.Message{EventName: sharedModel.EventJobUpdate, BudgetID: budgetID}, nil)

	require.Empty(t, hub.GetSocketSessions(budgetID))
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	_, _, err = conn.ReadMessage()
	require.Error(t, err)
}

func TestMessageForOneMemberReachesOnlyThem(t *testing.T) {
	budgetID, me := uuid.New(), uuid.New()
	hub, dial := dialPair(t, budgetID)
	mine, other := dial(me), dial(uuid.New())
	waitForSessions(t, hub, budgetID, 2)

	hub.Broadcast(sharedModel.Message{EventName: sharedModel.EventAgentRunEnded, BudgetID: budgetID, UserID: &me}, nil)

	var got sharedModel.Message
	_ = mine.SetReadDeadline(time.Now().Add(time.Second))
	require.NoError(t, mine.ReadJSON(&got))
	_ = other.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	require.Error(t, other.ReadJSON(&got), "another member heard of my chat")
}
