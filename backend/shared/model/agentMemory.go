package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type AgentWorkingMemory struct {
	ID        uuid.UUID       `json:"id"`
	BudgetID  uuid.UUID       `json:"budgetId"`
	Document  json.RawMessage `json:"document"`
	CreatedAt *time.Time      `json:"created_at,omitempty"`
	UpdatedAt *time.Time      `json:"updated_at,omitempty"`
	DeletedAt *time.Time      `json:"deleted_at,omitempty"`
}

type ObservationPriority string

const (
	ObservationPriorityHigh      ObservationPriority = "high"
	ObservationPriorityMedium    ObservationPriority = "medium"
	ObservationPriorityLow       ObservationPriority = "low"
	ObservationPriorityCompleted ObservationPriority = "completed"
)

type AgentObservations struct {
	Date                string              `json:"date"`
	Time                string              `json:"time"`
	Priority            ObservationPriority `json:"priority"`
	Text                string              `json:"text"`
	SupportingDetails   []string            `json:"supportingDetails"`
	ReferencedTimeRange string              `json:"referencedTimeRange"`
}

type AgentObservationalMemory struct {
	ID                uuid.UUID           `json:"id"`
	BudgetID          uuid.UUID           `json:"budgetId"`
	UserID            uuid.UUID           `json:"userId"`
	ConversationID    uuid.UUID           `json:"conversationId"`
	SequenceStart     int                 `json:"sequenceStart"`
	SequenceEnd       int                 `json:"sequenceEnd"`
	Observations      []AgentObservations `json:"observations"`
	CurrentTask       *string             `json:"currentTask"`
	SuggestedResponse *string             `json:"suggestedResponse"`
	CreatedAt         *time.Time          `json:"createdAt,omitempty"`
	UpdatedAt         *time.Time          `json:"updatedAt,omitempty"`
	DeletedAt         *time.Time          `json:"deletedAt,omitempty"`
}
