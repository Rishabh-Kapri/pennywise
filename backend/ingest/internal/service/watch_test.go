package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

type fakeSchedules struct {
	job.ScheduleStore
	ensured  []job.JobSchedule
	disabled []string
	err      error
}

func (f *fakeSchedules) EnsureSchedule(_ context.Context, s job.JobSchedule) error {
	f.ensured = append(f.ensured, s)
	return f.err
}

func (f *fakeSchedules) DisableSchedule(_ context.Context, name string) error {
	f.disabled = append(f.disabled, name)
	return nil
}

func TestRenewWatch(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	active := func() *model.MailConnection {
		return &model.MailConnection{ID: uuid.New(), Provider: "gmail", Account: "me@gmail.com", BudgetIDs: []uuid.UUID{uuid.New()}, Cursor: "stored"}
	}
	queue := &fakeBroker{}
	run := func(conns *fakeConns, p *fakeProvider, schedules *fakeSchedules) (WatchRenewal, error) {
		return newConnections(conns, p, queue, schedules).Watches.RenewWatch(ctx, uuid.New())
	}

	t.Run("extends the watch and keeps the sync position", func(t *testing.T) {
		conns := &fakeConns{conn: active()}
		res, err := run(conns, &fakeProvider{}, &fakeSchedules{})
		if err != nil || !res.Renewed || conns.watch != "" || conns.conn.Cursor != "stored" || !conns.watchUntil.Equal(watchExpiry) {
			t.Fatalf("%+v, %v, saved %q", res, err, conns.watch)
		}
		if len(queue.calls) != 1 || queue.calls[0].Type != model.JobTypeMailboxChanged {
			t.Fatalf("no daily check: %+v", queue.calls)
		}
	})

	t.Run("a mailbox with no position takes the new one", func(t *testing.T) {
		conn := active()
		conn.Cursor = ""
		conns := &fakeConns{conn: conn}
		if _, err := run(conns, &fakeProvider{}, &fakeSchedules{}); err != nil || conns.watch != "latest" {
			t.Fatalf("%v, saved %q", err, conns.watch)
		}
	})

	t.Run("skips paused and needs-reconnect mailboxes", func(t *testing.T) {
		paused := active()
		paused.PausedAt = &now
		broken := active()
		broken.Status = model.MailConnectionNeedsReconnect
		for _, conn := range []*model.MailConnection{paused, broken} {
			p := &fakeProvider{}
			res, err := run(&fakeConns{conn: conn}, p, &fakeSchedules{})
			if err != nil || res.Renewed || res.Skipped == "" || p.watched != 0 {
				t.Fatalf("%+v, %v, calls %d", res, err, p.watched)
			}
		}
	})

	t.Run("a deleted mailbox turns its schedule off", func(t *testing.T) {
		schedules := &fakeSchedules{}
		res, err := run(&fakeConns{}, &fakeProvider{}, schedules)
		if err != nil || res.Skipped == "" || len(schedules.disabled) != 1 {
			t.Fatalf("%+v, %v, %v", res, err, schedules.disabled)
		}
	})

	t.Run("refused credentials ask for a reconnect instead of retrying", func(t *testing.T) {
		conns := &fakeConns{conn: active()}
		res, err := run(conns, &fakeProvider{watchErr: errs.New(errs.CodeMailAuthFailed, "revoked")}, &fakeSchedules{})
		if err != nil || res.Skipped == "" || conns.failStatus != model.MailConnectionNeedsReconnect {
			t.Fatalf("%+v, %v, status %q", res, err, conns.failStatus)
		}
	})

	t.Run("a temporary failure retries", func(t *testing.T) {
		conns := &fakeConns{conn: active()}
		if _, err := run(conns, &fakeProvider{watchErr: errs.NewWith(errs.CodeMailRequestFailed, "503", errs.WithStatus(503))}, &fakeSchedules{}); err == nil || conns.failStatus != "" || conns.watch != "" {
			t.Fatalf("want retry without changing connection, got %v, %+v", err, conns)
		}
	})
}
