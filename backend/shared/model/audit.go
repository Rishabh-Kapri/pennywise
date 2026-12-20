package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type AuditOperation struct {
	ID, BudgetID uuid.UUID
	UserID       *uuid.UUID
	Kind, Source string
	Reverses     *uuid.UUID
	Increment    bool
}

type AuditEntry struct {
	ID        uuid.UUID     `json:"id"`
	Kind      string        `json:"kind"`
	Source    string        `json:"source"`
	Actor     string        `json:"actor"`
	UserID    *uuid.UUID    `json:"userId"`
	CreatedAt time.Time     `json:"createdAt"`
	Reversed  bool          `json:"reversed"`
	Reverses  *uuid.UUID    `json:"reverses,omitempty"`
	CanUndo   bool          `json:"canUndo"`
	Changes   []AuditChange `json:"changes"`
}

type AuditChange struct {
	Entity  string                     `json:"entity"`
	ID      uuid.UUID                  `json:"id"`
	Version int64                      `json:"version"`
	Action  string                     `json:"action"`
	Label   string                     `json:"label"`
	Fields  map[string]json.RawMessage `json:"fields"`
}

type AssignmentDelta struct {
	CategoryID   uuid.UUID `json:"categoryId"`
	Category     string    `json:"category"`
	Month        string    `json:"month"`
	Version      int64     `json:"version"`
	CurrentMinor int64     `json:"currentMinor"`
	DeltaMinor   int64     `json:"deltaMinor"`
}

// UndoStep is calculated again from stored history at confirmation. Clients
// only submit the identity and version seen at preview time.
type UndoStep struct {
	AssignmentDelta
	TransactionID *uuid.UUID                 `json:"transactionId,omitempty"`
	Label         string                     `json:"label,omitempty"`
	Patch         map[string]json.RawMessage `json:"patch,omitempty"`
}

func (s UndoStep) Key() uuid.UUID {
	if s.TransactionID != nil {
		return *s.TransactionID
	}
	return s.CategoryID
}

type MonthlyPlan struct {
	Revision   int64      `json:"revision"`
	CapturedAt *time.Time `json:"capturedAt"`
	Manual     bool       `json:"manual"`
	CanWrite   bool       `json:"canWrite"`
	Lines      []PlanLine `json:"lines"`
}
type PlanLine struct {
	Name     string  `json:"name"`
	Original float64 `json:"original"`
	Current  float64 `json:"current"`
	Opening  float64 `json:"opening"`
	Activity float64 `json:"activity"`
}

type Checkpoint struct {
	StatementID uuid.UUID `json:"-"`
	AccountID   uuid.UUID `json:"-"`
	Section     int       `json:"-"`
	Version     int64     `json:"version"`
	Cutoff      string    `json:"cutoff"`
	Expected    float64   `json:"expected"`
	Actual      float64   `json:"actual"`
	Verified    bool      `json:"verified"`
	Latest      string    `json:"latest"`
	CanVerify   bool      `json:"canVerify"`
}

// TransferStatus is a live read of a linked pair, starting with the requested entry.
type TransferStatus struct {
	Problem    string          `json:"problem,omitempty"`
	Entries    []TransferEntry `json:"entries"`
	CanConfirm bool            `json:"canConfirm"`
}

type TransferEntry struct {
	ID           uuid.UUID `json:"id"`
	Account      string    `json:"account"`
	Version      int64     `json:"version"`
	Confirmation string    `json:"confirmation"`
	Cutoff       string    `json:"cutoff,omitempty"`
}
