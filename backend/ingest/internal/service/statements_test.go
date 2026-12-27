package service

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func TestFetchStatementQueuesEachPDFOnTheServiceQueue(t *testing.T) {
	budget := uuid.New()
	conn := &model.MailConnection{ID: uuid.New(), Provider: "gmail", Account: "me@gmail.com", BudgetIDs: []uuid.UUID{budget}}
	provider := &fakeProvider{}
	queue := &fakeBroker{}
	s := &StatementService{
		Queue: queue, Connections: &fakeConns{conn: conn}, Providers: oneProvider{provider},
	}

	n, err := s.FetchStatement(context.Background(), budget, model.StatementFetchPayload{
		Provider: "gmail", MailAccount: "Me@Gmail.com", MessageID: "m1",
		Attachments: []model.MessageAttachment{
			{FileName: "statement.pdf", MimeType: "application/pdf", Size: 100},
			{FileName: "logo.png", MimeType: "image/png", Size: 100},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 || len(provider.attachments) != 1 || provider.attachments[0] != "statement.pdf" {
		t.Fatalf("queued %d, fetched %v", n, provider.attachments)
	}
	if len(queue.calls) != 1 {
		t.Fatalf("enqueued %d jobs", len(queue.calls))
	}
	call := queue.calls[0]
	if call.IdempotencyKey != "statement:"+budget.String()+":gmail:m1:0" {
		t.Fatal(call.IdempotencyKey)
	}
	if call.Type != model.JobTypeStatementImport || call.Queue != model.QueuePennywise ||
		call.BudgetID == nil || *call.BudgetID != budget {
		t.Fatalf("enqueued %+v", call)
	}
}
