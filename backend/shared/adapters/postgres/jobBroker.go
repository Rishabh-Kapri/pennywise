package postgres

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// The broker only moves jobs between states. It writes no history: the
// job.ObservedBroker decorator records each change through the JobLog port,
// so the history works the same whichever broker adapter is configured.
//
// locked_by, locked_at and heartbeat_at are never cleared: they describe the
// last attempt. Ownership checks always include status = 'running', so a stale
// lock on a queued or finished job means nothing.
type jobBroker struct {
	BaseRepository
}

func NewPgJobBrokerAdapter(pool *pgxpool.Pool) job.Broker {
	return &jobBroker{BaseRepository: NewBaseRepository(pool)}
}

// Enqueue implements [job.Broker]. A second Enqueue with the same
// (queue, type, idempotency key), or for the same (schedule, tick), returns the first
// job's ID with Duplicate set.
func (b *jobBroker) Enqueue(
	ctx context.Context,
	jobType string,
	payload []byte,
	opts ...job.EnqueueOption,
) (job.EnqueueResult, error) {
	o, err := job.ResolveEnqueueOptions(jobType, payload, opts...)
	if err != nil {
		return job.EnqueueResult{}, err
	}
	if len(o.Payload) == 0 {
		o.Payload = []byte("{}")
	}
	if !json.Valid(o.Payload) {
		return job.EnqueueResult{}, errs.NewWith(
			errs.CodeJobInvalidOption, "payload is not valid JSON", errs.WithDetail("type", o.Type),
		)
	}

	// Request metadata (correlation ID, origin service) travels with the job;
	// the runner restores it with Metadata.Context.
	metadata, err := json.Marshal(job.MetadataFromContext(ctx))
	if err != nil {
		return job.EnqueueResult{}, errs.Wrap(errs.CodeJobEnqueueFailed, "encode job metadata", err)
	}

	// DO NOTHING without a conflict target covers both unique indexes
	// (idempotency key and schedule tick). On a conflict no row comes back.
	var res job.EnqueueResult
	res.JobID, err = queryValue[uuid.UUID](ctx, b, `
		INSERT INTO jobs (
			budget_id, type, idempotency_key, payload, priority, max_attempts,
			metadata, root_job_id, parent_id, schedule_id, scheduled_for, run_at, queue
		)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		ON CONFLICT DO NOTHING
		RETURNING id`,
		o.BudgetID, o.Type, o.IdempotencyKey, o.Payload, o.Priority, o.MaxAttempts,
		metadata, o.RootJobID, o.ParentID, o.ScheduleID, o.ScheduledFor, o.RunAt, o.Queue,
	)
	if stderrors.Is(err, pgx.ErrNoRows) {
		res.Duplicate = true
		res.JobID, err = b.existingJobID(ctx, o)
		if err != nil {
			return job.EnqueueResult{}, err
		}
		return res, nil
	}
	if err != nil {
		return job.EnqueueResult{}, errs.Wrap(errs.CodeJobEnqueueFailed, "insert job", err,
			errs.WithDetail("type", o.Type))
	}
	return res, nil
}

// existingJobID finds the job an Enqueue collided with.
func (b *jobBroker) existingJobID(ctx context.Context, o job.EnqueueOptions) (uuid.UUID, error) {
	var (
		id  uuid.UUID
		err error
	)
	switch {
	case o.IdempotencyKey != "":
		id, err = queryValue[uuid.UUID](ctx, b,
			`SELECT id FROM jobs WHERE queue = $1 AND type = $2 AND idempotency_key = $3`,
			o.Queue, o.Type, o.IdempotencyKey)
	case o.ScheduleID != nil && o.ScheduledFor != nil:
		id, err = queryValue[uuid.UUID](ctx, b,
			`SELECT id FROM jobs WHERE schedule_id = $1 AND scheduled_for = $2`,
			o.ScheduleID, o.ScheduledFor)
	default:
		// Only those two unique indexes can make the insert a no-op.
		return uuid.Nil, errs.NewWith(errs.CodeJobEnqueueFailed,
			"insert conflicted without an idempotency key or schedule tick",
			errs.WithDetail("type", o.Type))
	}
	if err != nil {
		return uuid.Nil, errs.Wrap(errs.CodeJobLookupFailed, "find duplicate job", err,
			errs.WithDetail("type", o.Type))
	}
	return id, nil
}

// ClaimJob implements [job.Broker]. It looks once and never waits: with
// nothing ready it returns an error with code CodeJobsUnavailable. Waiting and
// polling are the runner's job.
//
// The claim and the decoding of the row happen in one transaction. A row that
// can't be decoded is marked dead in that transaction instead of being left
// running with no worker on it.
func (b *jobBroker) ClaimJob(ctx context.Context, queues []string, types []string, workerID string) (*job.Job, error) {
	if types == nil {
		types = []string{} // cardinality 0: any type
	}
	var claimed *job.Job
	err := b.InTx(ctx, func(ctx context.Context) error {
		// SKIP LOCKED: a row another worker is claiming right now is skipped,
		// not waited on, so two workers never get the same job.
		id, err := queryValue[uuid.UUID](ctx, b, `
			SELECT id FROM jobs
			WHERE queue = ANY($1) AND status = 'queued' AND deleted_at IS NULL AND run_at <= now()
				AND (cardinality($2::text[]) = 0 OR type = ANY($2))
			ORDER BY priority DESC, run_at
			LIMIT 1
			FOR UPDATE SKIP LOCKED`,
			queues, types,
		)
		if stderrors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.CodeJobsUnavailable, "no job ready to run")
		}
		if err != nil {
			return errs.Wrap(errs.CodeJobClaimFailed, "claim job", err, errs.WithDetail("worker_id", workerID))
		}
		claimed, err = queryOne(ctx, b, byName[job.Job], `
			UPDATE jobs SET
				status = 'running',
				attempt = attempt + 1,
				locked_by = $1,
				locked_at = now(),
				heartbeat_at = now(),
				started_at = COALESCE(started_at, now()),
				progress = NULL,
				updated_at = now()
			WHERE id = $2
			RETURNING `+jobColumns,
			workerID, id,
		)
		if err == nil {
			return nil
		}
		// The row came back but doesn't decode: retire it so it doesn't
		// block the queue, and commit that.
		if deadErr := b.exec(ctx, `
			UPDATE jobs SET status = 'dead', last_error = $2, completed_at = now(), updated_at = now()
			WHERE id = $1`, id, "job row could not be read: "+err.Error()); deadErr != nil {
			return errs.Wrap(errs.CodeJobClaimFailed, "retire unreadable job", deadErr,
				errs.WithDetail("job_id", id))
		}
		logger.Logger(ctx).Error("job row could not be read, marked dead", "job_id", id, "err", err)
		return nil
	})
	if err != nil {
		return nil, wrapUncoded(err, errs.CodeJobClaimFailed, "claim job")
	}
	if claimed == nil {
		return nil, errs.New(errs.CodeJobsUnavailable, "no job ready to run")
	}
	return claimed, nil
}

// Heartbeat implements [job.Broker].
func (b *jobBroker) Heartbeat(ctx context.Context, claim job.Claim) error {
	return b.updateClaimed(ctx, claim, "heartbeat", `heartbeat_at = now()`)
}

// UpdateProgress implements [job.Broker].
func (b *jobBroker) UpdateProgress(ctx context.Context, claim job.Claim, progress json.RawMessage) error {
	return b.updateClaimed(ctx, claim, "update progress",
		`progress = $4, heartbeat_at = now()`, jsonOrNull(progress))
}

// MarkCompleted implements [job.Broker].
// The attempt's duration is recorded in the job history by the
// ObservedBroker; the jobs row doesn't store it.
func (b *jobBroker) MarkCompleted(ctx context.Context, claim job.Claim, result json.RawMessage, _ time.Duration) error {
	return b.updateClaimed(ctx, claim, "mark completed",
		`status = 'succeeded', result = $4, completed_at = now()`, jsonOrNull(result))
}

// MarkPending implements [job.Broker]: the attempt failed and the job runs
// again at runAt. Whether attempts are left is the caller's decision; once
// they are used up, call MarkDead instead.
func (b *jobBroker) MarkPending(
	ctx context.Context,
	_ *job.Job,
	claim job.Claim,
	lastError string,
	runAt time.Time,
) error {
	return b.updateClaimed(ctx, claim, "mark pending",
		`status = 'queued', last_error = $4, run_at = $5`, lastError, runAt)
}

// ReleaseClaim implements [job.Broker]: the job goes back to queued, due now,
// and the attempt it was on is given back.
func (b *jobBroker) ReleaseClaim(ctx context.Context, claim job.Claim, _ string) error {
	return b.updateClaimed(ctx, claim, "release claim",
		`status = 'queued', attempt = GREATEST(attempt - 1, 0), run_at = now()`)
}

// Postpone implements [job.Broker].
func (b *jobBroker) Postpone(ctx context.Context, claim job.Claim, reason string, runAt time.Time) error {
	return b.updateClaimed(ctx, claim, "postpone",
		`status = 'queued', attempt = GREATEST(attempt - 1, 0), last_error = $4, run_at = $5`, reason, runAt)
}

// MarkDead implements [job.Broker].
// reason goes to the job history (ObservedBroker); the row keeps lastError.
func (b *jobBroker) MarkDead(ctx context.Context, claim job.Claim, lastError string, _ string) error {
	return b.updateClaimed(ctx, claim, "mark dead",
		`status = 'dead', last_error = $4, completed_at = now()`, lastError)
}

// updateClaimed applies set to the job only while claim still owns it. set
// may use $4 onward for args; $1..$3 are the claim.
//
// Zero rows updated means the claim is gone: the reaper requeued the job
// after missed heartbeats, someone cancelled it, or a newer attempt holds it.
func (b *jobBroker) updateClaimed(
	ctx context.Context,
	claim job.Claim,
	action string,
	set string,
	args ...any,
) error {
	changed, err := b.execChanged(ctx, `
		UPDATE jobs SET `+set+`, updated_at = now()
		WHERE id = $1 AND locked_by = $2 AND attempt = $3 AND status = 'running'`,
		append([]any{claim.JobID, claim.WorkerID, claim.Attempt}, args...)...,
	)
	if err != nil {
		return errs.Wrap(errs.CodeJobUpdateFailed, action, err, claimDetails(claim))
	}
	if !changed {
		return errs.NewWith(errs.CodeJobClaimLost, action+": job is no longer owned by this worker",
			claimDetails(claim))
	}
	return nil
}

// RequeueStaleRunning implements [job.Broker]: running jobs whose heartbeat
// is older than staleThreshold go back to queued, or to dead when no attempts
// are left. Uses the database clock, so app servers with skewed clocks agree.
func (b *jobBroker) RequeueStaleRunning(
	ctx context.Context,
	staleThreshold time.Duration,
	reaperID string,
) ([]job.ReapedJob, error) {
	reaped, err := queryList(ctx, b, byName[job.ReapedJob], `
		WITH stale AS (
			SELECT id, locked_by FROM jobs
			WHERE status = 'running'
				AND COALESCE(heartbeat_at, locked_at) < now() - make_interval(secs => $1)
			FOR UPDATE SKIP LOCKED
		)
		UPDATE jobs SET
			status = CASE WHEN attempt >= max_attempts
				THEN 'dead'::job_status ELSE 'queued'::job_status END,
			completed_at = CASE WHEN attempt >= max_attempts THEN now() END,
			last_error = 'no heartbeat from ' || COALESCE(stale.locked_by, 'unknown worker'),
			run_at = now(),
			updated_at = now()
		FROM stale
		WHERE jobs.id = stale.id
		RETURNING jobs.id AS job_id, jobs.budget_id, jobs.type, jobs.attempt, jobs.status,
			COALESCE(stale.locked_by, 'unknown worker') AS locked_by`,
		staleThreshold.Seconds(),
	)
	if err != nil {
		return nil, errs.Wrap(errs.CodeJobUpdateFailed, "requeue stale jobs", err,
			errs.WithDetail("reaper_id", reaperID))
	}
	return reaped, nil
}

// jsonOrNull stores an empty result or progress as NULL, not as invalid JSON.
func jsonOrNull(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	return []byte(raw)
}

func claimDetails(claim job.Claim) errs.Option {
	return errs.WithDetails(map[string]any{
		"job_id":    claim.JobID,
		"worker_id": claim.WorkerID,
		"attempt":   claim.Attempt,
	})
}
