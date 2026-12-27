package service

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// watchRenewalCron renews every watch daily, as Gmail recommends. A watch lasts
// about 7 days, so a few failed runs in a row still don't lose it.
const (
	watchRenewalCron     = "0 3 * * *"
	watchRenewalTimezone = "UTC"
)

// WatchRenewal is what one RenewWatch did; it becomes the job's result.
type WatchRenewal struct {
	Renewed bool   `json:"renewed"`
	Skipped string `json:"skipped,omitempty"`
}

// WatchService keeps providers pushing: a watch per mailbox, renewed on a schedule.
type WatchService struct {
	Connections repository.MailConnectionRepository
	Providers   MailProviders
	// Schedules renews each mailbox's watch. Nil when the job queue can't
	// keep schedules (no queue, or the memory driver).
	Schedules job.ScheduleStore
	Syncs     *SyncRequests
}

// RenewWatch extends a mailbox's push notifications, leaving its sync position
// where it is. A mailbox that's gone, paused or needs reconnecting is skipped
// with a nil error, so the job doesn't retry.
func (s *WatchService) RenewWatch(ctx context.Context, connectionID uuid.UUID) (WatchRenewal, error) {
	conn, err := s.Connections.GetByID(ctx, connectionID)
	if errs.HasCode(err, errs.CodeConnectionNotFound) {
		s.disableSchedule(ctx, connectionID)
		return WatchRenewal{Skipped: "connection is gone"}, nil
	}
	if err != nil {
		return WatchRenewal{}, err
	}
	if skip := unusable(conn); skip != "" {
		return WatchRenewal{Skipped: skip}, nil
	}

	provider, err := s.Providers.For(conn.Provider)
	if err != nil {
		return WatchRenewal{}, err
	}
	cursor, expiresAt, err := provider.Watch(ctx, *conn)
	if err != nil {
		// A temporary failure isn't recorded: the old watch still runs.
		skip, err := saveRefusal(ctx, s.Connections, conn.ID, err)
		return WatchRenewal{Skipped: skip}, err
	}
	if err := s.saveWatch(ctx, conn, cursor, expiresAt); err != nil {
		return WatchRenewal{}, err
	}
	// A push can get lost, and a quiet mailbox gets none, so look once a day.
	if _, err := s.Syncs.check(ctx, conn, "daily-"+time.Now().UTC().Format(time.DateOnly)); err != nil {
		return WatchRenewal{}, err
	}
	return WatchRenewal{Renewed: true}, nil
}

// stop ends a mailbox's push notifications and their renewal. It's best
// effort: Sync skips a paused or deleted mailbox anyway, and the watch runs out
// by itself. Failing would strand a user whose Google access has already ended.
func (s *WatchService) stop(ctx context.Context, conn *model.MailConnection) {
	provider, err := s.Providers.For(conn.Provider)
	if err == nil {
		err = provider.StopWatch(ctx, *conn)
	}
	if err != nil {
		logger.Logger(ctx).Warn("stop watch failed", "connection_id", conn.ID, "err", err)
	}
	s.disableSchedule(ctx, conn.ID)
}

// ensureSchedule creates the mailbox's renewal schedule, or turns it back
// on. A mailbox without one loses its pushes when the watch runs out, so a
// failure here fails the request.
func (s *WatchService) ensureSchedule(ctx context.Context, connectionID uuid.UUID) error {
	if s.Schedules == nil {
		return nil
	}
	payload, err := json.Marshal(model.MailboxWatch{ConnectionID: connectionID})
	if err != nil {
		return errs.Wrap(errs.CodeInternalError, "encode watch schedule", err)
	}
	next, err := jobrunner.NextCronRun(watchRenewalCron, watchRenewalTimezone, time.Now())
	if err != nil {
		return err
	}
	return s.Schedules.EnsureSchedule(ctx, job.JobSchedule{
		Name:      model.MailboxWatchScheduleName(connectionID),
		Type:      model.JobTypeMailboxStartWatch,
		Queue:     model.QueueIngest,
		Payload:   payload,
		Cron:      watchRenewalCron,
		Timezone:  watchRenewalTimezone,
		NextRunAt: next,
	})
}

// disableSchedule is best effort: RenewWatch skips a paused or deleted
// mailbox anyway.
func (s *WatchService) disableSchedule(ctx context.Context, connectionID uuid.UUID) {
	if s.Schedules == nil {
		return
	}
	if err := s.Schedules.DisableSchedule(ctx, model.MailboxWatchScheduleName(connectionID)); err != nil {
		logger.Logger(ctx).Warn("disable watch schedule failed", "connection_id", connectionID, "err", err)
	}
}

// Send a position only when initializing the watch. Replaying a stored cursor
// here could restore it after a concurrent pause and reconnect cleared it.
func (s *WatchService) saveWatch(ctx context.Context, conn *model.MailConnection, cursor string, expiry time.Time) error {
	if conn.Cursor != "" {
		cursor = ""
	}
	if err := s.Connections.SaveWatch(ctx, conn.ID, cursor, expiry, nil); err != nil {
		return err
	}
	if conn.Cursor == "" {
		conn.Cursor = cursor
	}
	conn.WatchExpiry = &expiry
	return nil
}
