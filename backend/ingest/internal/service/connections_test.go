package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/ingest/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// newConnections builds a ConnectionService with what it depends on around conns.
func newConnections(conns *fakeConns, p *fakeProvider, queue Enqueuer, schedules job.ScheduleStore) *ConnectionService {
	syncs := &SyncRequests{Queue: queue, Connections: conns}
	return &ConnectionService{
		Connections: conns,
		Providers:   oneProvider{p},
		Watches:     &WatchService{Connections: conns, Providers: oneProvider{p}, Schedules: schedules, Syncs: syncs},
		Syncs:       syncs,
	}
}

func TestConnect(t *testing.T) {
	ctx := context.Background()
	budget := uuid.New()
	var queue *fakeBroker
	connect := func(p *fakeProvider, conns *fakeConns) (*model.MailConnection, error) {
		queue = &fakeBroker{}
		s := newConnections(conns, p, queue, nil)
		return s.Connect(ctx, budget, "gmail", ports.ConsentGrant{Code: "code"})
	}

	t.Run("saves the mailbox and its watch", func(t *testing.T) {
		conns := &fakeConns{}
		conn, err := connect(&fakeProvider{}, conns)
		if err != nil {
			t.Fatal(err)
		}
		if string(conns.savedCreds) != "sealed" || conns.watch != "latest" || conn.Cursor != "latest" || conn.Account != "me@gmail.com" {
			t.Fatalf("%+v %+v", conns, conn)
		}
		if len(queue.calls) != 1 || queue.calls[0].Type != model.JobTypeMailboxChanged {
			t.Fatalf("mail missed before connecting isn't fetched: %+v", queue.calls)
		}
	})

	t.Run("adding a budget keeps pending mail", func(t *testing.T) {
		c := &fakeConns{watch: "17"}
		conn, err := connect(&fakeProvider{}, c)
		if err != nil || conn.Cursor != "17" || c.watch != "17" {
			t.Fatalf("cursor %s, err %v", c.watch, err)
		}
	})
	t.Run("a refused code saves nothing", func(t *testing.T) {
		conns := &fakeConns{}
		boom := errors.New("refused")
		if _, err := connect(&fakeProvider{connectErr: boom}, conns); !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
		if conns.savedCreds != nil {
			t.Fatal("saved a mailbox")
		}
	})

	t.Run("a failed watch is recorded on the connection", func(t *testing.T) {
		conns := &fakeConns{}
		boom := errors.New("no pubsub")
		if _, err := connect(&fakeProvider{watchErr: boom}, conns); !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
		if conns.failStatus != model.MailConnectionError || conns.watch != "" {
			t.Fatalf("%+v", conns)
		}
	})
}

func TestSetPaused(t *testing.T) {
	ctx := context.Background()
	budget := uuid.New()
	now := time.Now()
	setup := func(p *fakeProvider, pausedAt *time.Time) (*ConnectionService, *fakeConns) {
		conns := &fakeConns{conn: &model.MailConnection{
			ID: uuid.New(), Provider: "gmail", BudgetIDs: []uuid.UUID{budget}, PausedAt: pausedAt,
		}}
		return newConnections(conns, p, nil, nil), conns
	}

	t.Run("pausing stops the watch", func(t *testing.T) {
		p := &fakeProvider{}
		s, conns := setup(p, nil)
		conn, err := s.SetPaused(ctx, budget, conns.conn.ID, true)
		if err != nil || conn.PausedAt == nil || p.stopped != 1 {
			t.Fatalf("conn = %+v, stopped = %d, err = %v", conn, p.stopped, err)
		}
	})

	t.Run("a failed stop still pauses", func(t *testing.T) {
		s, conns := setup(&fakeProvider{stopErr: errors.New("revoked")}, nil)
		conn, err := s.SetPaused(ctx, budget, conns.conn.ID, true)
		if err != nil || conn.PausedAt == nil {
			t.Fatalf("conn = %+v, err = %v", conn, err)
		}
	})

	t.Run("resuming starts a new watch from now", func(t *testing.T) {
		s, conns := setup(&fakeProvider{}, &now)
		conn, err := s.SetPaused(ctx, budget, conns.conn.ID, false)
		if err != nil || conn.PausedAt != nil || conns.watch != "latest" {
			t.Fatalf("conn = %+v, cursor = %q, err = %v", conn, conns.watch, err)
		}
	})

	t.Run("resuming with ended access asks for a reconnect", func(t *testing.T) {
		s, conns := setup(&fakeProvider{watchErr: errs.New(errs.CodeMailAuthFailed, "revoked")}, &now)
		conn, err := s.SetPaused(ctx, budget, conns.conn.ID, false)
		if err != nil || conn.PausedAt != nil || conn.Status != model.MailConnectionNeedsReconnect {
			t.Fatalf("conn = %+v, err = %v", conn, err)
		}
	})

	t.Run("a transient failure stays paused", func(t *testing.T) {
		s, conns := setup(&fakeProvider{watchErr: errors.New("google is down")}, &now)
		if _, err := s.SetPaused(ctx, budget, conns.conn.ID, false); err == nil || len(conns.paused) != 0 {
			t.Fatalf("paused calls = %v, err = %v", conns.paused, err)
		}
	})

	t.Run("resuming a running mailbox keeps its cursor", func(t *testing.T) {
		s, conns := setup(&fakeProvider{}, nil)
		if _, err := s.SetPaused(ctx, budget, conns.conn.ID, false); err != nil || conns.watch != "" {
			t.Fatalf("cursor = %q, err = %v", conns.watch, err)
		}
	})

	t.Run("another budget's mailbox reads as missing", func(t *testing.T) {
		s, conns := setup(&fakeProvider{}, nil)
		_, err := s.SetPaused(ctx, uuid.New(), conns.conn.ID, true)
		if !errs.HasCode(err, errs.CodeConnectionNotFound) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestDisconnect(t *testing.T) {
	ctx := context.Background()
	budget := uuid.New()
	setup := func(p *fakeProvider, remaining []uuid.UUID) (*ConnectionService, *fakeConns) {
		conns := &fakeConns{
			conn:      &model.MailConnection{ID: uuid.New(), Provider: "gmail", BudgetIDs: []uuid.UUID{budget}},
			remaining: remaining,
		}
		return newConnections(conns, p, nil, nil), conns
	}

	t.Run("the last budget stops the watch", func(t *testing.T) {
		p := &fakeProvider{}
		s, conns := setup(p, nil)
		if err := s.Disconnect(ctx, budget, conns.conn.ID); err != nil || p.stopped != 1 {
			t.Fatalf("stopped = %d, err = %v", p.stopped, err)
		}
	})

	t.Run("a mailbox other budgets use keeps its watch", func(t *testing.T) {
		p := &fakeProvider{}
		s, conns := setup(p, []uuid.UUID{uuid.New()})
		if err := s.Disconnect(ctx, budget, conns.conn.ID); err != nil || p.stopped != 0 {
			t.Fatalf("stopped = %d, err = %v", p.stopped, err)
		}
	})

	t.Run("a failed stop still disconnects", func(t *testing.T) {
		s, conns := setup(&fakeProvider{stopErr: errors.New("revoked")}, nil)
		if err := s.Disconnect(ctx, budget, conns.conn.ID); err != nil {
			t.Fatal(err)
		}
	})
}

func TestPauseAndResumeManageTheWatchSchedule(t *testing.T) {
	ctx := context.Background()
	budget := uuid.New()
	now := time.Now()
	setup := func(pausedAt *time.Time, schedules *fakeSchedules) (*ConnectionService, *fakeConns) {
		conns := &fakeConns{conn: &model.MailConnection{
			ID: uuid.New(), Provider: "gmail", BudgetIDs: []uuid.UUID{budget}, PausedAt: pausedAt,
		}}
		return newConnections(conns, &fakeProvider{}, nil, schedules), conns
	}

	t.Run("pausing disables it", func(t *testing.T) {
		schedules := &fakeSchedules{}
		s, conns := setup(nil, schedules)
		if _, err := s.SetPaused(ctx, budget, conns.conn.ID, true); err != nil {
			t.Fatal(err)
		}
		if len(schedules.disabled) != 1 || schedules.disabled[0] != model.MailboxWatchScheduleName(conns.conn.ID) {
			t.Fatalf("disabled %v", schedules.disabled)
		}
	})

	t.Run("resuming ensures it", func(t *testing.T) {
		schedules := &fakeSchedules{}
		s, conns := setup(&now, schedules)
		if _, err := s.SetPaused(ctx, budget, conns.conn.ID, false); err != nil {
			t.Fatal(err)
		}
		if len(schedules.ensured) != 1 {
			t.Fatalf("ensured %v", schedules.ensured)
		}
		got := schedules.ensured[0]
		if got.Name != model.MailboxWatchScheduleName(conns.conn.ID) || got.Type != model.JobTypeMailboxStartWatch ||
			got.Queue != model.QueueIngest || !got.NextRunAt.After(now) {
			t.Fatalf("schedule %+v", got)
		}
	})

	t.Run("a failed schedule leaves it paused so resume can be retried", func(t *testing.T) {
		s, conns := setup(&now, &fakeSchedules{err: errors.New("down")})
		if _, err := s.SetPaused(ctx, budget, conns.conn.ID, false); err == nil {
			t.Fatal("want an error")
		}
		if conns.conn.PausedAt == nil {
			t.Fatal("the connection was unpaused")
		}
	})
}
