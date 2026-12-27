// Package worker runs ingest's jobs. Like internal/handler (HTTP) and
// internal/pubsub (Gmail pushes) it is an inbound adapter: it turns a claimed
// job into calls on the ports and the outcome back into the job's result.
package worker

import (
	"cmp"
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/ingest/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// Syncer fetches a mailbox's new messages (service.SyncService).
type Syncer interface {
	Sync(ctx context.Context, n model.MailboxChanged, opts ...job.EnqueueOption) (service.SyncResult, error)
}

// Backfiller imports the emails a user chose (service.BackfillService).
type Backfiller interface {
	Backfill(
		ctx context.Context, budgetID, connectionID uuid.UUID, externalIDs []string, opts ...job.EnqueueOption,
	) (service.BackfillResult, error)
}

// Deps are what the handlers call.
type Deps struct {
	Broker     job.Broker
	Syncs      Syncer
	Backfills  Backfiller
	Watches    *service.WatchService
	Statements *service.StatementService
}

// Run claims and runs jobs from model.QueueIngest, where every ingest job is
// queued, until ctx is cancelled and in-flight jobs finish. With no broker
// (JOB_DRIVER unset) it returns at once.
func Run(ctx context.Context, deps Deps) error {
	if deps.Broker == nil {
		logger.Logger(ctx).Info("job worker off (JOB_DRIVER not set)")
		return nil
	}

	w, err := jobrunner.NewWorker(
		deps.Broker,
		jobrunner.WithConcurrency(2),
		jobrunner.WithQueues([]string{model.QueueIngest}),
		jobrunner.WithPrefix("ingest"),
	)
	if err != nil {
		return errs.Wrap(errs.CodeWorkerCreateError, "create job worker failed", err)
	}
	w.RegisterJobHandler(model.JobTypeMailboxChanged, mailboxChanged(deps.Syncs))
	w.RegisterJobHandler(model.JobTypeMailboxBackfill, mailboxBackfill(deps.Backfills))
	w.RegisterJobHandler(model.JobTypeMailboxStartWatch, mailboxRenewWatch(deps.Watches))
	w.RegisterJobHandler(model.JobTypeStatementFetch, statementFetch(deps.Statements))

	if err := w.Run(ctx); err != nil {
		return errs.Wrap(errs.CodeWorkerRunError, "worker run failed", err)
	}
	return nil
}

// childOf makes queued messages children of j, so they show under it on the
// Jobs screen.
func childOf(j *job.Job) []job.EnqueueOption {
	return []job.EnqueueOption{job.WithRootJobID(cmp.Or(j.RootJobID, &j.ID)), job.WithParentID(&j.ID)}
}

// handle is a handler that decodes a job's payload for run and returns run's
// result as the job's. run gets the options that make what it queues the job's
// children.
func handle[P, R any](
	run func(ctx context.Context, payload P, opts ...job.EnqueueOption) (R, error),
) jobrunner.HandlerFunc {
	return func(ctx context.Context, j *job.Job) (json.RawMessage, error) {
		payload, err := jobrunner.DecodePayload[P](j)
		if err != nil {
			return nil, err
		}
		result, err := run(ctx, payload, childOf(j)...)
		if err != nil {
			return nil, err
		}
		return jobrunner.EncodeResult(result)
	}
}

// handleForBudget is handle for a job that must name a budget.
func handleForBudget[P, R any](
	run func(ctx context.Context, budgetID uuid.UUID, payload P, opts ...job.EnqueueOption) (R, error),
) jobrunner.HandlerFunc {
	return func(ctx context.Context, j *job.Job) (json.RawMessage, error) {
		ctx, budgetID, err := jobrunner.BudgetContext(ctx, j)
		if err != nil {
			return nil, err
		}
		return handle(func(ctx context.Context, payload P, opts ...job.EnqueueOption) (R, error) {
			return run(ctx, budgetID, payload, opts...)
		})(ctx, j)
	}
}

// statementFetch handles model.JobTypeStatementFetch: it downloads a statement
// email's PDFs and queues a statement.import child per file.
func statementFetch(statements *service.StatementService) jobrunner.HandlerFunc {
	return handleForBudget(func(
		ctx context.Context, budgetID uuid.UUID, p model.StatementFetchPayload, opts ...job.EnqueueOption,
	) (map[string]int, error) {
		n, err := statements.FetchStatement(ctx, budgetID, p, opts...)
		return map[string]int{"queued": n}, err
	})
}

// mailboxChanged handles model.JobTypeMailboxChanged: it syncs the mailbox, and
// each new message becomes a message.received child. A retry is safe: the
// cursor only moves once everything is queued, and idempotency keys drop what
// already was.
func mailboxChanged(syncs Syncer) jobrunner.HandlerFunc {
	return handle(syncs.Sync)
}

// mailboxRenewWatch handles model.JobTypeMailboxStartWatch, queued by the
// connection's schedule.
func mailboxRenewWatch(watches *service.WatchService) jobrunner.HandlerFunc {
	return handle(func(
		ctx context.Context, p model.MailboxWatch, _ ...job.EnqueueOption,
	) (service.WatchRenewal, error) {
		return watches.RenewWatch(ctx, p.ConnectionID)
	})
}

// mailboxBackfill handles model.JobTypeMailboxBackfill: it fetches the emails
// the user chose, and each becomes a message.received child.
func mailboxBackfill(backfills Backfiller) jobrunner.HandlerFunc {
	return handleForBudget(func(
		ctx context.Context, budgetID uuid.UUID, p model.MailboxBackfill, opts ...job.EnqueueOption,
	) (service.BackfillResult, error) {
		return backfills.Backfill(ctx, budgetID, p.ConnectionID, p.ExternalIDs, opts...)
	})
}
