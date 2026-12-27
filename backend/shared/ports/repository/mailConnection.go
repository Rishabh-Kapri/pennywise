package repository

import (
	"context"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

// MailboxStore holds connected mailboxes and the budgets they feed.
type MailboxStore interface {
	// Upsert connects a mailbox to a budget. Connecting a mailbox that is
	// already connected replaces its credentials, adds the budget (once),
	// marks it active and unpauses it, so "reconnect" and "add to another
	// budget" are the same call. A paused one loses its cursor, so it starts
	// again from now and mail from the pause isn't fetched.
	Upsert(ctx context.Context, provider, account string, credentials []byte, budgetID uuid.UUID) (*model.MailConnection, error)
	GetByID(ctx context.Context, id uuid.UUID) (*model.MailConnection, error)
	// GetByAccount finds the connection a provider notification is about.
	GetByAccount(ctx context.Context, provider, account string) (*model.MailConnection, error)
	// ListByBudget lists the mailboxes feeding a budget.
	ListByBudget(ctx context.Context, budgetID uuid.UUID) ([]model.MailConnection, error)
	// DetachBudget removes a budget. Removing the last one deletes the
	// connection and its credentials; an empty BudgetIDs in the result says
	// so.
	DetachBudget(ctx context.Context, id, budgetID uuid.UUID) (*model.MailConnection, error)
	// SetPaused pauses or resumes a connection, leaving its status alone.
	SetPaused(ctx context.Context, id uuid.UUID, paused bool) (*model.MailConnection, error)
}

// MailSync records how reading each mailbox is going.
type MailSync interface {
	// ListWatchesExpiring lists enabled connections whose watch is missing or
	// ends before the given time, for renewal. Connections waiting for the
	// user to reconnect and paused ones are left out.
	ListWatchesExpiring(ctx context.Context, before time.Time) ([]model.MailConnection, error)
	// SaveWatch updates expiry and initializes a cursor only on first watch or resume.
	// Pass an empty cursor for expiry-only renewals.
	SaveWatch(ctx context.Context, id uuid.UUID, cursor string, expiresAt time.Time, resumedAt *time.Time) error
	// SaveSync atomically advances the observed cursor after delivery. A concurrent
	// sync invalidates the snapshot and must be retried from the new position.
	SaveSync(ctx context.Context, id uuid.UUID, checkpoint MailCheckpoint) error
	// SaveFailure preserves the sync cursor except during a pause, when a
	// failed resume must still start with a fresh watch on reconnect.
	SaveFailure(ctx context.Context, id uuid.UUID, status model.MailConnectionStatus, lastError string) error
}

// MailConnectionRepository stores connected mailboxes. Accounts are compared
// case-insensitively (stored lowercase). Lookups that find nothing return an
// error with code CONNECTION_NOT_FOUND that also matches ErrNotFound.
type MailConnectionRepository interface {
	MailboxStore
	MailSync
}

// MailCheckpoint pairs the cursor with the start of its fetch, before any
// provider snapshot. Recovery can safely overlap but must never leave a gap.
type MailCheckpoint struct {
	Previous, Cursor string
	StartedAt        time.Time
	WatchExpiry      *time.Time
}
