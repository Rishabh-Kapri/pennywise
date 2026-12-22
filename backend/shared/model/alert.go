package model

import (
	"time"

	"github.com/google/uuid"
)

// Alert is a reminder that holds right now: it goes away by itself when the
// payment arrives or someone confirms it.
type Alert struct {
	ID uuid.UUID `json:"id"`
	// Key names what it's about, so the same reminder is never added twice.
	Key string `json:"-"`
	// Kind says where it leads: bill, card, owed, repeat or sync.
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Read      bool      `json:"read"`
	CreatedAt time.Time `json:"createdAt"`
	// UserID limits it to one member. Nil: everyone in the budget.
	UserID *uuid.UUID `json:"-"`
}

// MailGap is a mailbox that stopped being read without the user pausing it.
type MailGap struct {
	ID             uuid.UUID
	UserID         *uuid.UUID
	Since          time.Time
	NeedsReconnect bool
}
