package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/ingest/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// backfillMaxEmails bounds one backfill, which is every email in the window.
const backfillMaxEmails = 2000

// backfillWindow is the emails a backfill can choose from.
var backfillWindow = ports.Query{Days: 30, MaxResults: backfillMaxEmails}

// BackfillResult is what one Backfill did.
type BackfillResult struct {
	Counts
}

// BackfillService imports older emails the user picks.
type BackfillService struct {
	Queue       Enqueuer
	Connections repository.MailConnectionRepository
	Providers   MailProviders
	Ingest      IngestService
}

// BackfillCandidates lists the recent emails in one of budgetID's mailboxes,
// without bodies, for the user to choose from. Nothing is queued.
func (s *BackfillService) BackfillCandidates(
	ctx context.Context,
	budgetID, connectionID uuid.UUID,
) ([]ports.InboundMessage, error) {
	conn, provider, err := s.mailbox(ctx, budgetID, connectionID)
	if err != nil {
		return nil, err
	}
	return provider.Search(ctx, *conn, backfillWindow)
}

// QueueBackfill queues the job that imports the emails named by externalIDs, at
// most as many as BackfillCandidates lists. The same choice queued twice maps to
// the same job. Returns CodeConnectionNotFound for another budget's mailbox.
func (s *BackfillService) QueueBackfill(
	ctx context.Context,
	budgetID, connectionID uuid.UUID,
	externalIDs []string,
) (job.EnqueueResult, error) {
	if len(externalIDs) == 0 || len(externalIDs) > backfillMaxEmails {
		return job.EnqueueResult{}, errs.New(errs.CodeIngestInvalidMessage,
			"choose at most %d emails", backfillMaxEmails)
	}
	conn, provider, err := s.mailbox(ctx, budgetID, connectionID)
	if err != nil {
		return job.EnqueueResult{}, err
	}

	ids := slices.Compact(slices.Sorted(slices.Values(externalIDs))) // the same choice, however it's listed
	candidates, err := provider.SearchIDs(ctx, *conn, backfillWindow)
	if err != nil {
		return job.EnqueueResult{}, err
	}
	allowed := make(map[string]bool, len(candidates))
	for _, id := range candidates {
		allowed[id] = true
	}
	for _, id := range ids {
		if id == "" || !allowed[id] {
			return job.EnqueueResult{}, errs.New(errs.CodeIngestInvalidMessage, "choose only recent emails from the backfill list")
		}
	}
	choice := sha256.Sum256([]byte(strings.Join(ids, "\x00")))
	payload := model.MailboxBackfill{ConnectionID: conn.ID, Account: conn.Account, ExternalIDs: ids}
	return enqueue(ctx, s.Queue, model.JobTypeMailboxBackfill, payload,
		job.WithQueue(model.QueueIngest),
		job.WithBudgetID(&budgetID),
		job.WithIdempotencyKey(budgetID.String()+":"+conn.ID.String()+":"+hex.EncodeToString(choice[:])))
}

// Backfill queues the emails named by externalIDs for budgetID. An ID the
// mailbox doesn't have is ignored. Re-importing an email is a duplicate, not a
// second job. opts apply to each queued message.
func (s *BackfillService) Backfill(
	ctx context.Context,
	budgetID, connectionID uuid.UUID,
	externalIDs []string,
	opts ...job.EnqueueOption,
) (BackfillResult, error) {
	conn, provider, err := s.mailbox(ctx, budgetID, connectionID)
	if err != nil {
		return BackfillResult{}, err
	}
	jobrunner.ReportProgress(ctx, job.Progress{Message: "Reading the emails", Total: len(externalIDs)})
	messages, err := provider.Fetch(ctx, *conn, externalIDs)
	if err != nil {
		return BackfillResult{}, err
	}

	counts, err := queueAll(ctx, s.Ingest, []uuid.UUID{budgetID}, messages, opts)
	return BackfillResult{Counts: counts}, err
}

// mailbox returns a connection budgetID may use, and its provider.
func (s *BackfillService) mailbox(
	ctx context.Context,
	budgetID, id uuid.UUID,
) (*model.MailConnection, ports.MailProvider, error) {
	conn, err := connectionFor(ctx, s.Connections, budgetID, id)
	if err != nil {
		return nil, nil, err
	}
	provider, err := s.Providers.For(conn.Provider)
	return conn, provider, err
}
