package postgres

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// Watch implements [job.Watcher] with LISTEN: a trigger on jobs notifies when
// one is queued. It holds a connection of its own, since one from the pool would
// be gone for good.
func (b *jobBroker) Watch(ctx context.Context, queues []string, wake func()) error {
	conn, err := pgx.ConnectConfig(ctx, b.DB.Config().ConnConfig)
	if err != nil {
		return errs.Wrap(errs.CodeJobLookupFailed, "connect to watch jobs", err)
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_ = conn.Close(closeCtx)
	}()
	if _, err := conn.Exec(ctx, "LISTEN jobs_queued"); err != nil {
		return errs.Wrap(errs.CodeJobLookupFailed, "listen for queued jobs", err)
	}
	wake() // for what was queued before LISTEN
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return errs.Wrap(errs.CodeJobLookupFailed, "wait for queued jobs", err)
		}
		if slices.Contains(queues, n.Payload) {
			wake()
		}
	}
}

// NextDue implements [job.Watcher]. It uses the database's clock, as ClaimJob does.
func (b *jobBroker) NextDue(ctx context.Context, queues, types []string) (*time.Duration, error) {
	seconds, err := queryValue[*float64](ctx, b, `
		SELECT EXTRACT(EPOCH FROM min(run_at) - now())::float8 FROM jobs
		WHERE queue = ANY($1) AND status = 'queued' AND deleted_at IS NULL AND type = ANY($2)`, queues, types)
	if err != nil {
		return nil, errs.Wrap(errs.CodeJobLookupFailed, "find the next due job", err)
	}
	if seconds == nil {
		return nil, nil
	}
	return new(time.Duration(*seconds * float64(time.Second))), nil
}

var _ job.Watcher = (*jobBroker)(nil)
