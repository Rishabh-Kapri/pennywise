package postgres

import (
	stderrors "errors"

	"github.com/jackc/pgx/v5/pgxpool"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

const jobColumns = `id, budget_id, type, queue, COALESCE(idempotency_key, '') AS idempotency_key,
	payload, status, priority, max_attempts, attempt, metadata, root_job_id, parent_id, schedule_id,
	scheduled_for, progress, result, run_at, started_at, completed_at, locked_at,
	locked_by, COALESCE(last_error, '') AS last_error, created_at, updated_at, deleted_at, agent_run_id`

type jobStore struct {
	jobReader
	jobControl
}

func NewPgJobStoreAdapter(pool *pgxpool.Pool) job.JobStore {
	reader := jobReader{NewBaseRepository(pool)}
	return &jobStore{reader, jobControl{reader.BaseRepository, reader}}
}

// wrapUncoded gives a job code to errors that didn't come from this adapter:
// InTx returns BeginTx and Commit failures (including ctx cancellation) as is.
// Errors that already carry a code pass through unchanged, and the cause stays
// reachable, so errors.Is(err, context.Canceled) still works.
func wrapUncoded(err error, code errs.Code, action string) error {
	var coded *errs.Error
	if err == nil || stderrors.As(err, &coded) {
		return err
	}
	return errs.Wrap(code, action, err)
}
