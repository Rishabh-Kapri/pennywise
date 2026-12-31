package model

import (
	"encoding/json"

	"github.com/google/uuid"
)

// Websocket event names. Must stay in sync with
// react-frontend/src/features/websocket/events.ts.
const (
	EventTransactionCreated = "pennywise::transaction::created"
	// EventPipelineUpdate broadcasts a pipeline_runs row to the budget's
	// websocket clients whenever the run changes.
	EventPipelineUpdate = "pennywise::pipeline::update"
	// EventJobUpdate tells the budget's websocket clients a job changed.
	EventJobUpdate = "pennywise::jobs::update"
	// EventAlertsUpdate tells the budget's websocket clients its reminders
	// changed. It carries nothing: which ones a member sees depends on them.
	EventAlertsUpdate = "pennywise::alerts::update"
	// EventAgentRunEnded tells the person who asked that the outcome of their
	// chat run is saved (AgentRunEnded). The chat's own stream normally ends
	// first; this covers a run that died before it could say so.
	EventAgentRunEnded = "pennywise::chat::run-ended"
	// EventResync tells every websocket client that updates were lost, so it
	// should load what it shows again.
	EventResync = "pennywise::resync"
	// EventAgentChatSubscribe is the only event a client may send: it joins
	// the client to its own chat stream's room.
	EventAgentChatSubscribe = "pennywise::agent::chat::subscribe"
)

// AgentRunEnded is the data of EventAgentRunEnded.
type AgentRunEnded struct {
	RunID uuid.UUID `json:"runId"`
}

type Message struct {
	EventName string          `json:"eventName"`
	Data      json.RawMessage `json:"data"`
	BudgetID  uuid.UUID       `json:"budgetId"`
	UserID    *uuid.UUID      `json:"userId,omitempty"`
	RoomID    *string         `json:"roomId,omitempty"`
}
