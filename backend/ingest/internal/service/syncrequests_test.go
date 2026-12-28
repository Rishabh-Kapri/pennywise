package service

import (
	"context"
	"testing"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func TestMailboxChangedDedupesRedeliveries(t *testing.T) {
	broker := &fakeBroker{}
	s := &SyncRequests{Queue: broker}
	n := model.MailboxChanged{Provider: "Gmail", Account: " Me@Gmail.com ", Cursor: "100"}

	first, err := s.Changed(context.Background(), n)
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.Changed(context.Background(), n)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Duplicate || again.JobID != first.JobID {
		t.Fatalf("redelivery made a new job: %+v vs %+v", again, first)
	}
	if key := broker.calls[0].IdempotencyKey; key != "gmail:me@gmail.com:100" {
		t.Fatalf("key = %q", key)
	}
	if broker.calls[0].Type != model.JobTypeMailboxChanged {
		t.Fatalf("type = %q", broker.calls[0].Type)
	}
}

func TestMailboxChangedRejects(t *testing.T) {
	_, err := (&SyncRequests{Queue: &fakeBroker{}}).
		Changed(context.Background(), model.MailboxChanged{Provider: "gmail", Account: "a@b.c"})
	if !errs.HasCode(err, errs.CodeIngestInvalidMessage) {
		t.Fatalf("missing cursor: err = %v", err)
	}
	_, err = (&SyncRequests{Queue: NewEnqueuer(nil)}).
		Changed(context.Background(), model.MailboxChanged{Provider: "gmail", Account: "a@b.c", Cursor: "1"})
	if !errs.HasCode(err, errs.CodeIngestQueueUnavailable) {
		t.Fatalf("no queue: err = %v", err)
	}
}

func TestMailboxTest(t *testing.T) {
	budget := uuid.New()
	conn := &model.MailConnection{Provider: "gmail", Account: "me@example.com", BudgetIDs: []uuid.UUID{budget}}
	broker := &fakeBroker{}
	s := &SyncRequests{Queue: broker, Connections: &fakeConns{conn: conn}}
	ctx := context.Background()

	first, err := s.Test(ctx, budget, "gmail", conn.Account)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Test(ctx, budget, "gmail", conn.Account)
	if err != nil {
		t.Fatal(err)
	}
	if second.Duplicate || second.JobID == first.JobID {
		t.Fatalf("repeat was deduped: %+v vs %+v", second, first)
	}
	if broker.calls[0].Queue != model.QueueIngest || broker.calls[0].Type != model.JobTypeMailboxChanged {
		t.Fatalf("%+v", broker.calls[0])
	}

	_, err = s.Test(ctx, uuid.New(), "gmail", conn.Account)
	if !errs.HasCode(err, errs.CodeConnectionNotFound) {
		t.Fatalf("other budget: %v", err)
	}
	if len(broker.calls) != 2 {
		t.Fatalf("queued for another budget: %d jobs", len(broker.calls))
	}
}
