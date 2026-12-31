package websocket

import (
	"encoding/json"
	"testing"
	"time"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

func TestDeliverSurvivesAClosedClient(t *testing.T) {
	c := &Client{Send: make(chan sharedModel.Message)}
	close(c.Send)
	deliver(c, sharedModel.Message{}, 0)
}

func TestDeliverGivesUpOnAStuckClient(t *testing.T) {
	c := &Client{Send: make(chan sharedModel.Message)} // nothing reading
	done := make(chan bool)
	go func() { done <- deliver(c, sharedModel.Message{}, 10*time.Millisecond) }()
	select {
	case sent := <-done:
		if sent {
			t.Fatal("deliver says a client that isn't reading got the message")
		}
	case <-time.After(time.Second):
		t.Fatal("deliver blocked on a client that isn't reading")
	}
}

// Penny can be answering in one chat while another is open.
func TestAClientFollowsSeveralChats(t *testing.T) {
	budget, user := uuid.New(), uuid.New()
	c := &Client{UserID: user, BudgetID: budget, Send: make(chan sharedModel.Message, 4)}
	hub := NewConnectionHub().(*connectionHub)
	hub.connections[budget] = map[*Client]bool{c: true}
	room := func(chat string) string { return hub.agentRoomKey(budget.String(), user.String(), chat, "chat") }
	subscribe := func(asUser uuid.UUID, chat string) {
		data, err := json.Marshal(map[string]string{"streamId": chat, "budgetId": budget.String(), "userId": asUser.String()})
		if err != nil {
			t.Fatal(err)
		}
		hub.Broadcast(sharedModel.Message{EventName: sharedModel.EventAgentChatSubscribe, BudgetID: budget, UserID: &user,
			RoomID: new(room(chat)), Data: data}, c)
	}
	received := func(chat string) int {
		hub.Broadcast(sharedModel.Message{EventName: "pennywise::agent::chat::stream", BudgetID: budget, RoomID: new(room(chat))}, nil)
		n := len(c.Send)
		for range n {
			<-c.Send
		}
		return n
	}
	subscribe(user, "one")
	subscribe(user, "two")
	subscribe(user, "two")
	subscribe(uuid.New(), "three")
	for chat, want := range map[string]int{"one": 1, "two": 1, "three": 0} {
		if got := received(chat); got != want {
			t.Errorf("chat %s: got %d messages, want %d", chat, got, want)
		}
	}

	hub.leaveRoomsLocked(c)
	delete(hub.connections[budget], c)
	subscribe(user, "one") // sent just before it disconnected
	if len(hub.rooms) != 0 || len(hub.clientRooms) != 0 {
		t.Errorf("a gone client is still in %v", hub.rooms)
	}
}
