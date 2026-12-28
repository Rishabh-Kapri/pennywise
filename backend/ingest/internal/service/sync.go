package service

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/ingest/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// SyncResult is what one Sync did; it becomes the job's result.
type SyncResult struct {
	// Skipped says why nothing was fetched; empty when the sync ran.
	Skipped string `json:"skipped,omitempty"`
	Fetched int    `json:"fetched"`
	Counts
	Cursor string `json:"cursor,omitempty"`
}

// SyncService fetches a mailbox's new messages and queues them for cipher.
type SyncService struct {
	Connections repository.MailConnectionRepository
	Budgets     repository.BudgetRepository
	Providers   MailProviders
	Ingest      IngestService
}

// Sync fetches what arrived in the notified mailbox since its stored cursor,
// queues each message for every live budget of the connection, then saves the
// new cursor.
//
// Problems a retry can't fix (no connection, disabled, credentials refused) are
// recorded on the connection and returned as a Skipped result with a nil error,
// so the job completes instead of retrying. A returned error means "try again":
// the cursor isn't moved, so the retry fetches the same messages and the
// idempotency keys drop the ones already queued.
//
// opts apply to each queued message.
func (s *SyncService) Sync(
	ctx context.Context,
	n model.MailboxChanged,
	opts ...job.EnqueueOption,
) (SyncResult, error) {
	log := logger.Logger(ctx)
	jobrunner.ReportProgress(ctx, job.Progress{Message: "Reading the mailbox"})

	conn, err := s.Connections.GetByAccount(ctx, n.Provider, n.Account)
	if errs.HasCode(err, errs.CodeConnectionNotFound) {
		// e.g. a mailbox go-gmail still watches but ingest doesn't know yet
		return SyncResult{Skipped: "no connection for this mailbox"}, nil
	}
	if err != nil {
		return SyncResult{}, err
	}
	if skip := unusable(conn); skip != "" {
		return SyncResult{Skipped: skip}, nil
	}
	budgets, err := s.liveBudgets(ctx, conn.BudgetIDs)
	if err != nil {
		return SyncResult{}, err
	}
	if len(budgets) == 0 {
		return SyncResult{Skipped: "none of the connection's budgets exist"}, nil
	}
	provider, err := s.Providers.For(conn.Provider)
	if err != nil {
		return SyncResult{}, err // config problem: retried, then dead
	}

	startedAt := time.Now().UTC()
	messages, cursor, err := provider.FetchSince(ctx, *conn)
	if errs.HasCode(err, errs.CodeMailCursorExpired) {
		result, recoveryErr := s.recoverHistory(ctx, provider, conn, budgets, opts)
		if recoveryErr == nil {
			return result, nil
		}
		err = recoveryErr
	}
	if err != nil {
		if skip := recordFailure(ctx, s.Connections, conn.ID, err); skip != "" {
			log.Warn("mailbox sync skipped", "connection_id", conn.ID, "reason", skip, "err", err)
			return SyncResult{Skipped: skip}, nil
		}
		return SyncResult{}, err
	}

	counts, err := queueAll(ctx, s.Ingest, budgets, messages, opts)
	if err != nil {
		return SyncResult{}, err // cursor not saved: the retry refetches
	}
	// Only now, with every message queued, move the cursor forward.
	if err := s.Connections.SaveSync(ctx, conn.ID, repository.MailCheckpoint{Previous: conn.Cursor, Cursor: cursor, StartedAt: startedAt}); err != nil {
		return SyncResult{}, err
	}
	res := SyncResult{Fetched: len(messages), Counts: counts, Cursor: cursor}
	log.Info("mailbox synced", "connection_id", conn.ID, "fetched", res.Fetched,
		"queued", res.Queued, "duplicates", res.Duplicates, "dropped", res.Dropped)
	return res, nil
}

// recoverHistory queues everything that arrived since the last sync, for a
// mailbox whose cursor has expired, and starts a new watch.
//
// Watch first so arrivals during the search remain replayable. A retry can
// overlap the previous batch because Accept deduplicates by message and budget.
func (s *SyncService) recoverHistory(ctx context.Context, p ports.MailProvider, c *model.MailConnection, budgets []uuid.UUID, opts []job.EnqueueOption) (SyncResult, error) {
	startedAt := time.Now().UTC()
	cursor, expiry, err := p.Watch(ctx, *c)
	if err != nil {
		return SyncResult{}, err
	}
	since := c.CreatedAt
	if c.LastSyncAt != nil {
		since = *c.LastSyncAt
	}
	ids, err := p.RecoveryIDs(ctx, *c, since)
	if err != nil {
		return SyncResult{}, err
	}
	result := SyncResult{Cursor: cursor}
	for batch := range slices.Chunk(ids, 100) {
		messages, err := p.Fetch(ctx, *c, batch)
		if err != nil {
			return SyncResult{}, err
		}
		counts, err := queueAll(ctx, s.Ingest, budgets, messages, opts)
		if err != nil {
			return SyncResult{}, err
		}
		result.Fetched += len(messages)
		result.add(counts)
	}
	return result, s.Connections.SaveSync(ctx, c.ID, repository.MailCheckpoint{
		Previous: c.Cursor, Cursor: cursor, StartedAt: startedAt, WatchExpiry: &expiry,
	})
}

// liveBudgets drops budgets that were deleted since they were attached
// (budget_ids has no foreign key).
func (s *SyncService) liveBudgets(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	live := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		_, err := s.Budgets.GetById(ctx, id)
		if errors.Is(err, repository.ErrNotFound) {
			continue // deleted (budgets are soft-deleted)
		}
		if err != nil {
			return nil, err
		}
		live = append(live, id)
	}
	return live, nil
}
