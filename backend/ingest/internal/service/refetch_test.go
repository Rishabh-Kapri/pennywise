package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/ingest/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func TestRefetchGmail(t *testing.T) {
	budget := uuid.New()
	conn := &model.MailConnection{Account: "me@example.com", Provider: "gmail", BudgetIDs: []uuid.UUID{budget}}
	verified := true
	p := &fakeProvider{msgs: []ports.InboundMessage{{Source: "email", Provider: "gmail", MailAccount: conn.Account, ExternalID: "abc", SenderVerified: &verified, Body: `<style>@media screen {.td {padding:0 25px}}</style><p>Paid 500<span hidden>secret</span></p>`}}}
	s := &RefetchService{Connections: &fakeConns{conn: conn}, Providers: oneProvider{p}}
	fetch := func(id uuid.UUID, key string) (model.ReceivedMessage, error) {
		return s.RefetchGmail(context.Background(), id, conn.Account, key)
	}
	if _, err := fetch(uuid.New(), "abc"); !errs.HasCode(err, errs.CodeConnectionNotFound) {
		t.Fatalf("other budget: %v", err)
	}
	if _, err := fetch(budget, "missing"); err == nil {
		t.Fatal("missing accepted")
	}
	msg, err := fetch(budget, "abc")
	if err != nil || msg.Body != "Paid 500" || msg.UnverifiedEmail() {
		t.Fatalf("fresh message: %+v %v", msg, err)
	}
	now := time.Now()
	conn.PausedAt = &now
	if _, err := fetch(budget, "abc"); err == nil {
		t.Fatal("paused mailbox accepted")
	}
}
