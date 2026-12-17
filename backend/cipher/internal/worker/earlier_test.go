package worker

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/google/uuid"
)

type fakeChildJobs struct{ children []job.Job }

func (f fakeChildJobs) ListChildren(context.Context, uuid.UUID, uuid.UUID) ([]job.Job, error) {
	return f.children, nil
}

func statementMessage() model.ReceivedMessage {
	msg := testMessage
	verified := true
	msg.SenderVerified = &verified
	msg.MailAccount = "someone@example.com"
	msg.Attachments = []model.MessageAttachment{{ID: "b", FileName: "statement.pdf", MimeType: "application/pdf"}}
	return msg
}

// Attempt 1 read the email as a statement and queued its fetch, then failed
// to queue the report. Attempt 2's model now says "transaction"; the step
// must still finish the statement path and not start an extract.
func TestRetryKeepsTheStatementPath(t *testing.T) {
	broker := &fakeBroker{}
	checker := &fakeChecker{verdict: ports.TxnVerdict{IsTransaction: true, MessageType: "transaction"}}
	deps := WorkerDeps{
		Broker:   broker,
		Pipeline: fakePipeline{checker: checker},
		Jobs:     fakeChildJobs{children: []job.Job{{ID: uuid.New(), Type: model.JobTypeStatementFetch}}},
	}
	j, _ := newJob(t, statementMessage())
	j.Attempt = 2
	if _, err := withEarlierChoice(deps, messageReceived(deps))(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	for _, e := range broker.got {
		if e.jobType == model.JobTypeMessageExtract {
			t.Fatalf("the retry started the transaction path too: %+v", broker.got)
		}
	}
	if len(broker.got) != 2 || decodeReport(t, broker.got[1].payload).Outcome != model.MessageOutcomeStatement {
		t.Fatalf("enqueued %+v, want the fetch (deduped) and the statement report", broker.got)
	}
	if checker.budget != uuid.Nil {
		t.Error("the model was asked again")
	}
}

// A step that already queued its next job is done: the retry doesn't run it.
func TestRetryAfterTheNextJobWasQueuedDoesNothing(t *testing.T) {
	broker := &fakeBroker{}
	next := uuid.New()
	ran := false
	deps := WorkerDeps{
		Broker: broker,
		Jobs:   fakeChildJobs{children: []job.Job{{ID: next, Type: model.JobTypeMessageExtract}}},
	}
	j, _ := newJob(t, testMessage)
	j.Attempt = 2
	out, err := withEarlierChoice(deps, func(context.Context, *job.Job) (json.RawMessage, error) {
		ran = true
		return nil, nil
	})(context.Background(), j)
	if err != nil {
		t.Fatal(err)
	}
	if ran || len(broker.got) != 0 {
		t.Fatalf("the step ran again: ran=%v enqueued=%+v", ran, broker.got)
	}
	var res model.MessageStepResult
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatal(err)
	}
	if res.NextJobID == nil || *res.NextJobID != next || res.NextJobType != model.JobTypeMessageExtract {
		t.Fatalf("result = %+v", res)
	}
}

// K5: a password two accounts share doesn't name the account.
func TestOnlyOwner(t *testing.T) {
	saved := []savedStatementPassword{
		{accountID: uuid.New(), password: "shared"},
		{accountID: uuid.New(), password: "own"},
		{accountID: uuid.New(), password: "shared"},
	}
	if onlyOwner(saved, 0) || onlyOwner(saved, 2) {
		t.Fatal("a shared password named an account")
	}
	if !onlyOwner(saved, 1) {
		t.Fatal("an account's own password didn't name it")
	}
}
