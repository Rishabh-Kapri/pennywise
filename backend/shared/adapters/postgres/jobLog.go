package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

type jobLog struct {
	BaseRepository
}

func NewPgJobLogAdapter(pool *pgxpool.Pool) job.JobLog {
	return &jobLog{BaseRepository: NewBaseRepository(pool)}
}

// Append implements [job.JobLog]. ID and CreatedAt are set by the database.
func (l *jobLog) Append(ctx context.Context, e job.JobEvent) error {
	return appendJobEvent(ctx, l.Executor(ctx), e)
}

func appendJobEvent(ctx context.Context, db DBTX, e job.JobEvent) error {
	_, err := db.Exec(
		ctx, `
		INSERT INTO job_events (job_id, type, status, attempt, actor, error, reason, duration_ms, next_run_at)
		VALUES ($1, $2::job_event_type, $3::job_status, $4, $5, NULLIF($6, ''), NULLIF($7, ''), $8, $9)`,
		e.JobID, string(e.Type), string(e.Status), e.Attempt, e.Actor, e.Error, e.Reason, e.DurationMs, e.NextRunAt,
	)
	if err != nil {
		return errs.Wrap(errs.CodeJobEventAppendFailed, "append job event", err,
			errs.WithDetail("job_id", e.JobID), errs.WithDetail("event", string(e.Type)))
	}
	return nil
}
