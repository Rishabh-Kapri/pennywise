package model

import (
	"time"

	"github.com/google/uuid"
)

// SyncStatus says how far a budget's automatic imports can be trusted. Every
// member sees it, so it names no mailbox but the caller's own.
type SyncStatus struct {
	// Connected: at least one mailbox feeds the budget.
	Connected bool `json:"connected"`
	// IncompleteSince is when the first mailbox stopped being read; bank
	// emails after it may be missing.
	IncompleteSince *time.Time `json:"incompleteSince,omitempty"`
	// LastImportAt is when a message last became a transaction.
	LastImportAt *time.Time `json:"lastImportAt,omitempty"`
	// Failed counts imports that gave up in the last 30 days.
	Failed int `json:"failed"`
	// Mailboxes are the caller's own.
	Mailboxes []MailboxImport `json:"mailboxes"`
}

type MailboxImport struct {
	ID           uuid.UUID  `json:"id"`
	LastImportAt *time.Time `json:"lastImportAt,omitempty"`
}
