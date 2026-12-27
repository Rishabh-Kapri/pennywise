package service

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/ingest/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// fakeConns holds one connection and remembers what was saved on it.
type fakeConns struct {
	repository.MailConnectionRepository
	conn       *model.MailConnection // nil: no such mailbox
	remaining  []uuid.UUID           // budgets left after DetachBudget
	savedSync  string
	checkpoint repository.MailCheckpoint
	savedCreds []byte
	watch      string // the cursor saved with the watch
	watchUntil time.Time
	paused     []bool
	failStatus model.MailConnectionStatus
}

func (f *fakeConns) GetByAccount(context.Context, string, string) (*model.MailConnection, error) {
	if f.conn == nil {
		return nil, errs.New(errs.CodeConnectionNotFound, "not found")
	}
	return f.conn, nil
}

func (f *fakeConns) GetByID(ctx context.Context, _ uuid.UUID) (*model.MailConnection, error) {
	return f.GetByAccount(ctx, "", "")
}

func (f *fakeConns) Upsert(
	_ context.Context, provider, account string, creds []byte, budget uuid.UUID,
) (*model.MailConnection, error) {
	f.savedCreds = creds
	return &model.MailConnection{
		ID: uuid.New(), Provider: provider, Account: account, BudgetIDs: []uuid.UUID{budget}, Cursor: f.watch,
	}, nil
}

func (f *fakeConns) DetachBudget(context.Context, uuid.UUID, uuid.UUID) (*model.MailConnection, error) {
	return &model.MailConnection{ID: f.conn.ID, BudgetIDs: f.remaining}, nil
}

func (f *fakeConns) SetPaused(_ context.Context, _ uuid.UUID, paused bool) (*model.MailConnection, error) {
	f.paused = append(f.paused, paused)
	updated := *f.conn
	updated.PausedAt = nil
	if paused {
		updated.PausedAt = new(time.Now())
	}
	updated.Status = cmp.Or(f.failStatus, updated.Status)
	return &updated, nil
}

func (f *fakeConns) SaveWatch(_ context.Context, _ uuid.UUID, cursor string, until time.Time, _ *time.Time) error {
	if cursor != "" {
		f.watch = cursor
	}
	f.watchUntil = until
	return nil
}

func (f *fakeConns) SaveSync(_ context.Context, _ uuid.UUID, cp repository.MailCheckpoint) error {
	f.checkpoint = cp
	f.savedSync = cp.Cursor
	return nil
}

func (f *fakeConns) SaveFailure(_ context.Context, _ uuid.UUID, s model.MailConnectionStatus, _ string) error {
	f.failStatus = s
	return nil
}

type fakeBudgets struct {
	repository.BudgetRepository
	deleted map[uuid.UUID]bool
}

func (f *fakeBudgets) GetById(_ context.Context, id uuid.UUID) (*model.Budget, error) {
	if f.deleted[id] {
		return nil, repository.ErrNotFound
	}
	return &model.Budget{}, nil
}

// fakeProvider is a mailbox holding msgs.
type fakeProvider struct {
	ports.MailProvider
	msgs       []ports.InboundMessage
	cursor     string // where FetchSince ends
	err        error  // FetchSince's
	connectErr error
	watchErr   error
	stopErr    error

	watched, stopped int // calls
	headerSearches   int
	query            ports.Query // the last Search
	since            time.Time   // the last RecoveryIDs
	attachments      []string    // file names downloaded
}

func (f *fakeProvider) Connect(context.Context, ports.ConsentGrant) (ports.ConnectedMailbox, error) {
	return ports.ConnectedMailbox{Account: "me@gmail.com", Credentials: []byte("sealed")}, f.connectErr
}

// watchExpiry is when a watch from fakeProvider ends; its cursor is "latest".
var watchExpiry = time.Unix(1000, 0)

func (f *fakeProvider) Watch(context.Context, model.MailConnection) (string, time.Time, error) {
	f.watched++
	return "latest", watchExpiry, f.watchErr
}

func (f *fakeProvider) StopWatch(context.Context, model.MailConnection) error {
	f.stopped++
	return f.stopErr
}

func (f *fakeProvider) FetchSince(context.Context, model.MailConnection) ([]ports.InboundMessage, string, error) {
	return f.msgs, f.cursor, f.err
}

func (f *fakeProvider) Search(_ context.Context, _ model.MailConnection, q ports.Query) ([]ports.InboundMessage, error) {
	f.headerSearches++
	f.query = q
	return f.msgs, nil
}

func (f *fakeProvider) RecoveryIDs(_ context.Context, _ model.MailConnection, since time.Time) ([]string, error) {
	f.since = since
	return []string{"gap"}, nil
}

func (f *fakeProvider) Fetch(_ context.Context, _ model.MailConnection, ids []string) ([]ports.InboundMessage, error) {
	var out []ports.InboundMessage
	for _, m := range f.msgs {
		if slices.Contains(ids, m.ExternalID) {
			out = append(out, m)
		}
	}
	return out, nil
}

func (f *fakeProvider) Attachment(_ context.Context, _ model.MailConnection, _, fileName string, _ int) ([]byte, error) {
	f.attachments = append(f.attachments, fileName)
	return []byte("%PDF-1.7"), nil
}

type oneProvider struct{ p ports.MailProvider }

func (o oneProvider) For(string) (ports.MailProvider, error) { return o.p, nil }

type fakeIngest struct {
	got []accepted
	err error
}

type accepted struct {
	budgets []uuid.UUID
	msg     ports.InboundMessage
}

func (f *fakeIngest) Accept(
	_ context.Context, budgets []uuid.UUID, msg ports.InboundMessage, _ ...job.EnqueueOption,
) (Accepted, error) {
	if f.err != nil {
		return Accepted{}, f.err
	}
	if msg.Body == "" {
		return Accepted{}, errs.New(errs.CodeIngestInvalidMessage, "no body")
	}
	f.got = append(f.got, accepted{budgets: budgets, msg: msg})
	out := Accepted{ExternalID: msg.ExternalID}
	for _, b := range budgets {
		out.Jobs = append(out.Jobs, Queued{BudgetID: b, JobID: uuid.New()})
	}
	return out, nil
}

var push = model.MailboxChanged{Provider: "gmail", Account: "me@gmail.com", Cursor: "200"}

func setupSync(conn *model.MailConnection, p *fakeProvider, deleted ...uuid.UUID) (*SyncService, *fakeConns, *fakeIngest) {
	conns := &fakeConns{conn: conn}
	ing := &fakeIngest{}
	gone := map[uuid.UUID]bool{}
	for _, id := range deleted {
		gone[id] = true
	}
	s := &SyncService{
		Connections: conns, Budgets: &fakeBudgets{deleted: gone}, Providers: oneProvider{p}, Ingest: ing,
	}
	return s, conns, ing
}

func TestSyncQueuesForLiveBudgetsThenMovesCursor(t *testing.T) {
	live, gone := uuid.New(), uuid.New()
	conn := &model.MailConnection{ID: uuid.New(), Provider: "gmail", BudgetIDs: []uuid.UUID{live, gone}, Cursor: "100"}
	p := &fakeProvider{cursor: "180", msgs: []ports.InboundMessage{
		{ExternalID: "m1", Body: "Rs 499 debited"},
		{ExternalID: "m2", Body: ""}, // can never be queued
	}}
	s, conns, ing := setupSync(conn, p, gone)

	res, err := s.Sync(context.Background(), push)
	if err != nil {
		t.Fatal(err)
	}
	if res.Fetched != 2 || res.Queued != 1 || res.Dropped != 1 || res.Cursor != "180" || res.Skipped != "" {
		t.Fatalf("result = %+v", res)
	}
	if len(ing.got) != 1 || len(ing.got[0].budgets) != 1 || ing.got[0].budgets[0] != live {
		t.Fatalf("queued for %+v, want only the live budget", ing.got)
	}
	if conns.savedSync != "180" {
		t.Fatalf("cursor saved = %q", conns.savedSync)
	}
}

func TestSyncDoesNotMoveCursorWhenQueueingFails(t *testing.T) {
	conn := &model.MailConnection{ID: uuid.New(), BudgetIDs: []uuid.UUID{uuid.New()}}
	p := &fakeProvider{cursor: "180", msgs: []ports.InboundMessage{{ExternalID: "m1", Body: "b"}}}
	s, conns, ing := setupSync(conn, p)
	ing.err = errors.New("db down")

	if _, err := s.Sync(context.Background(), push); err == nil {
		t.Fatal("want an error so the job retries")
	}
	if conns.savedSync != "" {
		t.Fatal("cursor moved although messages weren't queued")
	}
}

func TestSyncSkipsWhatRetryingCantFix(t *testing.T) {
	budget := []uuid.UUID{uuid.New()}
	cases := map[string]struct {
		conn       *model.MailConnection
		fetchErr   error
		wantStatus model.MailConnectionStatus
	}{
		"unknown mailbox": {conn: nil},
		"disabled":        {conn: &model.MailConnection{ID: uuid.New(), BudgetIDs: []uuid.UUID{}}},
		"needs reconnect": {conn: &model.MailConnection{ID: uuid.New(), BudgetIDs: budget,
			Status: model.MailConnectionNeedsReconnect}},
		"token refused": {conn: &model.MailConnection{ID: uuid.New(), BudgetIDs: budget},
			fetchErr: errs.New(errs.CodeMailAuthFailed, "revoked"), wantStatus: model.MailConnectionNeedsReconnect},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			s, conns, _ := setupSync(tc.conn, &fakeProvider{err: tc.fetchErr})
			res, err := s.Sync(context.Background(), push)
			if err != nil || res.Skipped == "" {
				t.Fatalf("got (%+v, %v), want a skip and no error", res, err)
			}
			if conns.failStatus != tc.wantStatus {
				t.Fatalf("recorded status %q, want %q", conns.failStatus, tc.wantStatus)
			}
		})
	}
}

func TestSyncSkipsPausedConnection(t *testing.T) {
	now := time.Now()
	conn := &model.MailConnection{
		ID: uuid.New(), Provider: "gmail", Account: "me@gmail.com",
		BudgetIDs: []uuid.UUID{uuid.New()}, Status: model.MailConnectionActive, PausedAt: &now,
	}
	s, conns, _ := setupSync(conn, &fakeProvider{})
	res, err := s.Sync(context.Background(), model.MailboxChanged{Provider: "gmail", Account: "me@gmail.com"})
	if err != nil || res.Skipped == "" || conns.savedSync != "" {
		t.Fatalf("res = %+v, saved = %q, err = %v", res, conns.savedSync, err)
	}
}

func TestSyncRetriesTransientFetchErrors(t *testing.T) {
	conn := &model.MailConnection{ID: uuid.New(), BudgetIDs: []uuid.UUID{uuid.New()}}
	s, conns, _ := setupSync(conn, &fakeProvider{err: errs.NewWith(errs.CodeMailRequestFailed, "503", errs.WithStatus(503))})
	if _, err := s.Sync(context.Background(), push); err == nil {
		t.Fatal("want an error so the job retries")
	}
	if conns.failStatus != model.MailConnectionError {
		t.Fatalf("recorded status %q", conns.failStatus)
	}
}

func TestExpiredCursorRecoversOnlyAfterDelivery(t *testing.T) {
	last := time.Now().Add(-10 * 24 * time.Hour)
	for _, fail := range []bool{false, true} {
		c := &fakeConns{conn: &model.MailConnection{
			ID: uuid.New(), BudgetIDs: []uuid.UUID{uuid.New()}, LastSyncAt: &last, Cursor: "12",
		}}
		p := &fakeProvider{
			err:  errs.New(errs.CodeMailCursorExpired, "404"),
			msgs: []ports.InboundMessage{{ExternalID: "gap", Body: "paid"}},
		}
		ing := &fakeIngest{}
		if fail {
			ing.err = errors.New("queue offline")
		}
		s := &SyncService{Connections: c, Budgets: &fakeBudgets{}, Providers: oneProvider{p}, Ingest: ing}
		res, err := s.Sync(context.Background(), push)
		if !p.since.Equal(last) {
			t.Fatal(p.since)
		}
		if fail {
			if !errors.Is(err, ing.err) || c.watch != "" || c.savedSync != "" || c.failStatus != model.MailConnectionError {
				t.Fatalf("failed recovery: %+v %v", c, err)
			}
		} else if err != nil || res.Fetched != 1 || len(ing.got) != 1 || c.checkpoint.WatchExpiry == nil || c.checkpoint.Previous != "12" || c.savedSync != "latest" {
			t.Fatalf("recovery: %+v %v", res, err)
		}
	}
}

func (p *fakeProvider) SearchIDs(_ context.Context, _ model.MailConnection, q ports.Query) ([]string, error) {
	p.query = q
	var ids []string
	for _, msg := range p.msgs {
		ids = append(ids, msg.ExternalID)
	}
	return ids, nil
}
