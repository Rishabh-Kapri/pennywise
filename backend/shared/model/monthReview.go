package model

import (
	"time"

	"github.com/google/uuid"
)

// MonthReview is one month from its original plan to what was spent.
type MonthReview struct {
	Month string `json:"month"`
	// HasPlan: an original plan was saved, so Original means something.
	HasPlan    bool        `json:"hasPlan"`
	ReviewedAt *time.Time  `json:"reviewedAt,omitempty"`
	Lines      []MonthLine `json:"lines"`
	// ReadyToAssign is what can still be assigned now.
	ReadyToAssign float64 `json:"readyToAssign"`
}

type MonthLine struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Group string    `json:"group"`
	// Closing = Opening + Final - Spent. A negative one carries into the same
	// category next month, once.
	Opening  float64 `json:"opening"`
	Original float64 `json:"original"`
	Final    float64 `json:"final"`
	Spent    float64 `json:"spent"`
	Closing  float64 `json:"closing"`
	// Free is what the category can give up without going short: the least of
	// its closing and current balance, less its open bills.
	Free float64 `json:"-"`
	// Sources counts past moves into this category by where they came from.
	Sources map[uuid.UUID]int `json:"-"`
	Cover   *CoverSuggestion  `json:"cover,omitempty"`
}

// CoverSuggestion is where an overspent category could take money from.
type CoverSuggestion struct {
	From   *uuid.UUID `json:"from"` // nil: Ready to Assign
	Name   string     `json:"name"`
	Amount float64    `json:"amount"`
	Leaves float64    `json:"leaves"`
}

// MonthDetail is what's behind one line.
type MonthDetail struct {
	Changes      []AssignmentChange    `json:"changes"`
	Transactions []ExpectedTransaction `json:"transactions"`
}

type AssignmentChange struct {
	At     time.Time `json:"at"`
	Amount float64   `json:"amount"`
	// Other is the category on the other side of a move. Empty: Ready to Assign.
	Other string `json:"other"`
	Kind  string `json:"kind"`
}
