package service

import (
	"context"
	"strconv"
	"testing"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/ingest/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func TestQueueBackfill(t *testing.T) {
	ctx := context.Background()
	budget := uuid.New()
	conns := &fakeConns{conn: &model.MailConnection{
		ID: uuid.New(), Provider: "gmail", Account: "me@example.com", BudgetIDs: []uuid.UUID{budget},
	}}
	broker := &fakeBroker{}
	provider := &fakeProvider{msgs: []ports.InboundMessage{{ExternalID: "a"}, {ExternalID: "b"}}}
	s := &BackfillService{
		Queue:       broker,
		Connections: conns,
		Providers:   oneProvider{provider},
	}
	if _, err := s.QueueBackfill(ctx, budget, conns.conn.ID, []string{"a", "outside"}); !errs.HasCode(err, errs.CodeIngestInvalidMessage) || len(broker.calls) != 0 {
		t.Fatalf("unlisted email: %v", err)
	}
	first, err := s.QueueBackfill(ctx, budget, uuid.New(), []string{"b", "a"})
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.QueueBackfill(ctx, budget, uuid.New(), []string{"a", "b", "a"})
	if err != nil {
		t.Fatal(err)
	}
	if provider.query != backfillWindow || provider.headerSearches != 0 {
		t.Fatalf("unexpected search: %+v, with headers %d", provider.query, provider.headerSearches)
	}
	if !again.Duplicate || again.JobID != first.JobID {
		t.Fatalf("same choice made a new job: %+v vs %+v", again, first)
	}
	if broker.calls[0].Queue != model.QueueIngest || broker.calls[0].Type != model.JobTypeMailboxBackfill {
		t.Fatalf("%+v", broker.calls[0])
	}

	if _, err := s.QueueBackfill(ctx, uuid.New(), uuid.New(), []string{"a"}); !errs.HasCode(err, errs.CodeConnectionNotFound) {
		t.Fatalf("got %v", err)
	}
	tooMany := make([]string, backfillMaxEmails+1)
	for i := range tooMany {
		tooMany[i] = strconv.Itoa(i)
	}
	if _, err := s.QueueBackfill(ctx, budget, uuid.New(), tooMany); !errs.HasCode(err, errs.CodeIngestInvalidMessage) {
		t.Fatalf("more than the candidates: %v", err)
	}
}

func TestBackfill(t *testing.T) {
	ctx := context.Background()
	budget := uuid.New()
	setup := func() (*BackfillService, *fakeIngest, *fakeProvider) {
		ingest := &fakeIngest{}
		provider := &fakeProvider{msgs: []ports.InboundMessage{
			{ExternalID: "a", Body: "Rs 10 debited"},
			{ExternalID: "b", Body: "Rs 20 debited"},
		}}
		conns := &fakeConns{conn: &model.MailConnection{Provider: "gmail", BudgetIDs: []uuid.UUID{budget}}}
		return &BackfillService{
			Connections: conns, Providers: oneProvider{provider}, Ingest: ingest,
		}, ingest, provider
	}

	t.Run("candidates queue nothing and are bounded", func(t *testing.T) {
		s, ingest, provider := setup()
		got, err := s.BackfillCandidates(ctx, budget, uuid.New())
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || len(ingest.got) != 0 {
			t.Fatalf("candidates %d, queued %d", len(got), len(ingest.got))
		}
		if provider.query.Days != 30 || provider.query.MaxResults != backfillMaxEmails {
			t.Fatalf("%+v", provider.query)
		}
	})

	t.Run("queues only what was chosen, for this budget", func(t *testing.T) {
		s, ingest, _ := setup()
		res, err := s.Backfill(ctx, budget, uuid.New(), []string{"b", "not-a-candidate"})
		if err != nil {
			t.Fatal(err)
		}
		if res.Queued != 1 || len(ingest.got) != 1 || ingest.got[0].msg.ExternalID != "b" {
			t.Fatalf("%+v %+v", res, ingest.got)
		}
		if got := ingest.got[0].budgets; len(got) != 1 || got[0] != budget {
			t.Fatalf("budgets %v", got)
		}
	})

	t.Run("another budget's mailbox reads as missing", func(t *testing.T) {
		s, ingest, _ := setup()
		_, err := s.Backfill(ctx, uuid.New(), uuid.New(), []string{"a"})
		if !errs.HasCode(err, errs.CodeConnectionNotFound) || len(ingest.got) != 0 {
			t.Fatalf("got %v, queued %d", err, len(ingest.got))
		}
		if _, err := s.BackfillCandidates(ctx, uuid.New(), uuid.New()); !errs.HasCode(err, errs.CodeConnectionNotFound) {
			t.Fatalf("got %v", err)
		}
	})
}
