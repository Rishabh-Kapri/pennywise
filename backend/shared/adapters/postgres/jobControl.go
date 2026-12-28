package postgres

import (
	"context"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// jobControl changes jobs no worker holds, on a person's request.
type jobControl struct {
	BaseRepository
	jobs jobReader
}

const requeue = `status = 'queued', attempt = 0, run_at = now(), completed_at = NULL`

// CancelJob implements [job.JobStore]. Only a queued job can be cancelled:
// a running handler can't be stopped from the database.
func (s *jobControl) CancelJob(ctx context.Context, jobID uuid.UUID, actor string) (*job.Job, error) {
	return s.changeOne(ctx, jobID, "cancel job", job.QueuedJobStatus,
		`status = 'cancelled', completed_at = now()`, job.JobEvent{Type: job.EventCancelled, Actor: actor})
}

// RetryDead implements [job.JobStore]: a dead job is queued again with its
// attempts reset, so it gets the full MaxAttempts.
func (s *jobControl) RetryDead(ctx context.Context, jobID uuid.UUID, actor string) (*job.Job, error) {
	return s.changeOne(ctx, jobID, "retry dead job", job.DeadJobStatus,
		requeue, job.JobEvent{Type: job.EventManualRetry, Actor: actor})
}

// changeOne changes a job that is in status from, and tells "no such job" apart
// from "wrong status".
func (s *jobControl) changeOne(
	ctx context.Context, jobID uuid.UUID, action string, from job.JobStatus, set string, event job.JobEvent,
) (*job.Job, error) {
	changed, err := s.change(ctx, action, set, event, `
		SELECT id FROM jobs WHERE id = $1 AND status = $2::job_status AND deleted_at IS NULL FOR UPDATE`, jobID, string(from))
	if err != nil {
		return nil, err
	}
	if len(changed) > 0 {
		return &changed[0], nil
	}
	current, err := s.jobs.GetJobByID(ctx, jobID)
	if err != nil {
		return nil, err
	}
	return nil, errs.NewWith(errs.CodeJobInvalidState, action+": job is not "+string(from),
		errs.WithDetail("job_id", jobID), errs.WithDetail("status", string(current.Status)))
}

// change updates the jobs target selects and locks, and records event for each
// in the same transaction: the store and its history share one database, so
// they can commit together.
func (s *jobControl) change(
	ctx context.Context, action, set string, event job.JobEvent, target string, args ...any,
) (changed []job.Job, err error) {
	err = s.InTx(ctx, func(ctx context.Context) (err error) {
		changed, err = queryAll(ctx, s, byName[job.Job], `WITH target AS (`+target+`)
			UPDATE jobs SET `+set+`, updated_at = now() WHERE id IN (SELECT id FROM target) RETURNING `+jobColumns, args...)
		for _, j := range changed {
			event.JobID, event.Status, event.Attempt = j.ID, j.Status, j.Attempt
			if err := appendJobEvent(ctx, s.Executor(ctx), event); err != nil {
				return err
			}
		}
		return err
	})
	return changed, wrapUncoded(err, errs.CodeJobUpdateFailed, action)
}

// RetryDeadByCode implements [job.JobStore].
func (s *jobControl) RetryDeadByCode(
	ctx context.Context, scope job.JobScope, code, actor string, limit int,
) (int, error) {
	retried, err := s.change(ctx, "retry dead jobs", requeue, job.JobEvent{Type: job.EventManualRetry, Actor: actor}, `
		SELECT j.id FROM jobs j
		WHERE j.deleted_at IS NULL AND j.status = 'dead' AND split_part(j.last_error, ': ', 1) = $1
			AND ((j.budget_id = $2 AND (NOT $6::boolean OR j.type <> $7))
				OR (j.budget_id IS NULL AND j.type = $3 AND lower(j.payload->>'account') = ANY($4)))
		ORDER BY j.updated_at LIMIT $5 FOR UPDATE SKIP LOCKED`,
		code, scope.BudgetID, model.JobTypeMailboxChanged, scope.Accounts, limit, scope.ExcludeMailboxBackfill, model.JobTypeMailboxBackfill)
	if err != nil {
		return 0, err
	}
	return len(retried), nil
}

// Dismiss implements [job.JobStore].
func (s *jobControl) Dismiss(ctx context.Context, jobIDs []uuid.UUID) error {
	return wrapUncoded(s.exec(ctx, `
		UPDATE jobs SET deleted_at = now(), updated_at = now()
		WHERE id = ANY($1) AND deleted_at IS NULL AND status NOT IN ('queued', 'running')`, jobIDs),
		errs.CodeJobUpdateFailed, "dismiss jobs")
}
