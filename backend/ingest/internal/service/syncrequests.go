package service

import (
	"context"
	"strings"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// SyncRequests queues the jobs that sync a mailbox (SyncService.Sync runs them).
type SyncRequests struct {
	Queue       Enqueuer
	Connections repository.MailConnectionRepository
}

// Changed queues a model.JobTypeMailboxChanged job for one provider
// notification. The same notification delivered twice (Pub/Sub is at least once)
// maps to the same job: the idempotency key is provider:account:cursor.
func (s *SyncRequests) Changed(ctx context.Context, n model.MailboxChanged) (job.EnqueueResult, error) {
	n.Provider = strings.ToLower(strings.TrimSpace(n.Provider))
	// Gmail reports the address as typed at signup; compare case-insensitively.
	n.Account = strings.ToLower(strings.TrimSpace(n.Account))
	if n.Provider == "" || n.Account == "" || n.Cursor == "" {
		return job.EnqueueResult{}, errs.New(errs.CodeIngestInvalidMessage,
			"mailbox notification needs provider, account and cursor")
	}

	return enqueue(ctx, s.Queue, model.JobTypeMailboxChanged, n,
		job.WithQueue(model.QueueIngest),
		job.WithIdempotencyKey(n.Provider+":"+n.Account+":"+n.Cursor))
}

// check queues a sync no push asked for. key separates it from other ones.
func (s *SyncRequests) check(ctx context.Context, conn *model.MailConnection, key string) (job.EnqueueResult, error) {
	return s.Changed(ctx, model.MailboxChanged{Provider: conn.Provider, Account: conn.Account, Cursor: key})
}

// SyncNow queues a sync of one of budgetID's mailboxes, from where the last
// one ended.
func (s *SyncRequests) SyncNow(ctx context.Context, budgetID, connectionID uuid.UUID) (job.EnqueueResult, error) {
	conn, err := connectionFor(ctx, s.Connections, budgetID, connectionID)
	if err != nil {
		return job.EnqueueResult{}, err
	}
	return s.check(ctx, conn, "manual-"+uuid.NewString())
}

// Test queues the job a provider push would, for a mailbox connected to
// budgetID. Each call gets its own cursor, so repeats aren't deduped; the sync
// itself starts from the connection's cursor either way. Returns
// CodeConnectionNotFound for a mailbox the budget isn't connected to.
func (s *SyncRequests) Test(
	ctx context.Context,
	budgetID uuid.UUID,
	provider, account string,
) (job.EnqueueResult, error) {
	conn, err := s.Connections.GetByAccount(ctx, provider, account)
	if err != nil {
		return job.EnqueueResult{}, err
	}
	if err := requireBudget(ctx, conn, budgetID); err != nil {
		return job.EnqueueResult{}, err
	}
	return s.check(ctx, conn, "test-"+uuid.NewString())
}
