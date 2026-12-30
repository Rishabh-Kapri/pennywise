package worker

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

type fakeBroker struct {
	job.Broker
	jobType string
	queue   string
	payload []byte
	err     error
}

func (b *fakeBroker) Enqueue(
	_ context.Context, jobType string, payload []byte, opts ...job.EnqueueOption,
) (job.EnqueueResult, error) {
	o, err := job.ResolveEnqueueOptions(jobType, payload, opts...)
	if err != nil {
		return job.EnqueueResult{}, err
	}
	b.jobType, b.queue, b.payload = jobType, o.Queue, payload
	return job.EnqueueResult{JobID: uuid.New()}, b.err
}

type fakeMessages struct {
	result    model.TransactionCreateResult
	err       error
	learned   *model.TransactionLearnPayload
	gotBudget uuid.UUID
	reported  []uuid.UUID
	reportErr error
	stale     bool
}

func (f *fakeMessages) RecordReport(ctx context.Context, reportJobID uuid.UUID, _ time.Time, _ model.PipelineReportPayload) (bool, error) {
	f.gotBudget, _ = utils.BudgetIDFromContext(ctx)
	f.reported = append(f.reported, reportJobID)
	return !f.stale, f.reportErr
}

func (f *fakeMessages) CreateTransaction(
	ctx context.Context, _ model.TransactionCreatePayload,
) (model.TransactionCreateResult, error) {
	f.gotBudget, _ = utils.BudgetIDFromContext(ctx)
	return f.result, f.err
}

func (f *fakeMessages) LearnTransaction(ctx context.Context, p model.TransactionLearnPayload) error {
	f.gotBudget, _ = utils.BudgetIDFromContext(ctx)
	f.learned = &p
	return f.err
}

func newJob(t *testing.T, payload any) (*job.Job, uuid.UUID) {
	t.Helper()
	p, err := json.Marshal(payload)
	require.NoError(t, err)
	budget := uuid.New()
	return &job.Job{ID: uuid.New(), Type: "test", BudgetID: &budget, Payload: p}, budget
}

func TestTransactionCreateQueuesReport(t *testing.T) {
	txnID := uuid.New()
	b := &fakeBroker{}
	m := &fakeMessages{result: model.TransactionCreateResult{TransactionIDs: []uuid.UUID{txnID}}}
	j, budget := newJob(t, model.TransactionCreatePayload{})

	if _, err := transactionCreate(Deps{Broker: b, Messages: m})(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	if m.gotBudget != budget {
		t.Fatalf("service saw budget %s", m.gotBudget)
	}
	if b.jobType != model.JobTypePipelineReport || b.queue != model.QueuePennywise {
		t.Fatalf("queued %s on %s", b.jobType, b.queue)
	}
	var report model.PipelineReportPayload
	require.NoError(t, json.Unmarshal(b.payload, &report))
	if report.Outcome != model.MessageOutcomeTransactionCreated || len(report.TransactionIDs) != 1 ||
		report.TransactionIDs[0] != txnID {
		t.Fatalf("%+v", report)
	}
}

func TestTransactionCreateFailureQueuesNothing(t *testing.T) {
	b := &fakeBroker{}
	m := &fakeMessages{err: errs.New(errs.CodeTransactionCreateFailed, "no")}
	j, _ := newJob(t, model.TransactionCreatePayload{})

	_, err := transactionCreate(Deps{Broker: b, Messages: m})(context.Background(), j)
	if !errs.HasCode(err, errs.CodeTransactionCreateFailed) {
		t.Fatalf("got %v", err)
	}
	if b.jobType != "" {
		t.Fatalf("queued %s", b.jobType)
	}
}

func TestBadJobs(t *testing.T) {
	deps := Deps{Broker: &fakeBroker{}, Messages: &fakeMessages{}}

	noBudget, _ := newJob(t, model.TransactionCreatePayload{})
	noBudget.BudgetID = nil
	if _, err := transactionCreate(deps)(context.Background(), noBudget); !errs.HasCode(err, errs.CodeJobInvalidPayload) {
		t.Fatalf("no budget: %v", err)
	}

	badPayload, _ := newJob(t, model.PipelineReportPayload{})
	badPayload.Payload = []byte("nope")
	if _, err := pipelineReport(deps)(context.Background(), badPayload); !errs.HasCode(err, errs.CodeJobInvalidPayload) {
		t.Fatalf("bad payload: %v", err)
	}
}

func TestPipelineReportQueuesLearning(t *testing.T) {
	b := &fakeBroker{}
	txn := uuid.New()
	j, _ := newJob(t, model.PipelineReportPayload{
		Outcome: model.MessageOutcomeTransactionCreated,
		Learn:   &model.TransactionLearnPayload{TransactionID: txn},
	})
	if _, err := pipelineReport(Deps{Broker: b, Messages: &fakeMessages{}})(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	if b.jobType != model.JobTypeTransactionLearn || b.queue != model.QueuePennywise {
		t.Fatalf("queued %s on %s", b.jobType, b.queue)
	}
}

func TestPipelineReportRecordsTheOutcomeFirst(t *testing.T) {
	b := &fakeBroker{}
	m := &fakeMessages{}
	j, budget := newJob(t, model.PipelineReportPayload{
		Outcome: model.MessageOutcomeTransactionCreated,
		Learn:   &model.TransactionLearnPayload{TransactionID: uuid.New()},
	})
	if _, err := pipelineReport(Deps{Broker: b, Messages: m})(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	if len(m.reported) != 1 || m.reported[0] != j.ID || m.gotBudget != budget {
		t.Fatalf("recorded %v for %s", m.reported, m.gotBudget)
	}

	// A failed save is retried, and nothing is learned before it lands.
	b = &fakeBroker{}
	m = &fakeMessages{reportErr: errs.New(errs.CodePipelineReportFailed, "db down")}
	if _, err := pipelineReport(Deps{Broker: b, Messages: m})(context.Background(), j); !errs.HasCode(err, errs.CodePipelineReportFailed) {
		t.Fatalf("err = %v", err)
	}
	if b.jobType != "" {
		t.Fatalf("queued %s before the outcome was saved", b.jobType)
	}
}

func TestPipelineReportWithoutLearningQueuesNothing(t *testing.T) {
	b := &fakeBroker{}
	j, _ := newJob(t, model.PipelineReportPayload{Outcome: model.MessageOutcomeUnverified})
	if _, err := pipelineReport(Deps{Broker: b, Messages: &fakeMessages{}})(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	if b.jobType != "" {
		t.Fatalf("queued %s", b.jobType)
	}
}

func TestTransactionLearn(t *testing.T) {
	m := &fakeMessages{}
	txn := uuid.New()
	j, budget := newJob(t, model.TransactionLearnPayload{TransactionID: txn, Confirmed: true})
	if _, err := transactionLearn(Deps{Messages: m})(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	if m.gotBudget != budget || m.learned == nil || m.learned.TransactionID != txn || !m.learned.Confirmed {
		t.Fatalf("learned %+v for %s", m.learned, m.gotBudget)
	}
}

func TestTransactionCreateDuplicateIsReportedAndLearnsNothing(t *testing.T) {
	b := &fakeBroker{}
	txn := uuid.New()
	started := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	m := &fakeMessages{result: model.TransactionCreateResult{
		TransactionIDs: []uuid.UUID{txn},
		ExistingSince:  started.Add(-time.Hour),
		Learn:          &model.TransactionLearnPayload{TransactionID: txn},
	}}
	j, _ := newJob(t, model.TransactionCreatePayload{})
	j.CreatedAt = started

	raw, err := transactionCreate(Deps{Broker: b, Messages: m})(context.Background(), j)
	require.NoError(t, err)
	var report model.PipelineReportPayload
	require.NoError(t, json.Unmarshal(b.payload, &report))
	if report.Outcome != model.MessageOutcomeTransactionDuplicate || report.Learn != nil {
		t.Fatalf("%+v", report)
	}
	var result model.TransactionCreateResult
	if err := json.Unmarshal(raw, &result); err != nil || !result.Duplicate {
		t.Fatalf("result = %s, %v", raw, err)
	}
}

// A retry finding the row its own earlier attempt saved still counts as created.
func TestTransactionCreateRetryIsNotADuplicate(t *testing.T) {
	b := &fakeBroker{}
	txn := uuid.New()
	started := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	m := &fakeMessages{result: model.TransactionCreateResult{
		TransactionIDs: []uuid.UUID{txn},
		ExistingSince:  started.Add(time.Second),
		Learn:          &model.TransactionLearnPayload{TransactionID: txn},
	}}
	j, _ := newJob(t, model.TransactionCreatePayload{})
	j.CreatedAt = started

	if _, err := transactionCreate(Deps{Broker: b, Messages: m})(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	var report model.PipelineReportPayload
	require.NoError(t, json.Unmarshal(b.payload, &report))
	if report.Outcome != model.MessageOutcomeTransactionCreated || report.Learn == nil {
		t.Fatalf("%+v", report)
	}
}

func TestTransactionCreatePossibleDuplicateWaitsForAPerson(t *testing.T) {
	maybe := uuid.New()
	broker := &fakeBroker{}
	deps := Deps{Broker: broker, Messages: &fakeMessages{result: model.TransactionCreateResult{PossibleDuplicateOf: &maybe}}}
	msg := model.ReceivedMessage{Source: "sms", Provider: "android", ExternalID: "m1"}
	j, budget := newJob(t, model.TransactionCreatePayload{Message: msg, DisplayText: "Spent Rs.7532"})

	if _, err := transactionCreate(deps)(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	if broker.jobType != model.JobTypePipelineReport || broker.queue != model.QueuePennywise {
		t.Fatalf("queued %s on %s", broker.jobType, broker.queue)
	}
	var report model.PipelineReportPayload
	require.NoError(t, json.Unmarshal(broker.payload, &report))
	if report.Outcome != model.MessageOutcomeNeedsReview || report.Review == nil || report.Review.Step != "create" ||
		report.Review.Text != "Spent Rs.7532" || report.Learn != nil {
		t.Fatalf("report %+v", report)
	}
	resume := report.Review.Resume
	if resume == nil || resume.JobType != model.JobTypeTransactionCreate || resume.Queue != model.QueuePennywise ||
		resume.IdempotencyKey == msg.IdempotencyKey(budget) {
		t.Fatalf("resume %+v", resume)
	}
	var again model.TransactionCreatePayload
	require.NoError(t, json.Unmarshal(resume.Payload, &again))
	if !again.AllowDuplicate || again.Message.IdempotencyKey(budget) != resume.IdempotencyKey {
		t.Fatalf("resume payload %+v", again)
	}
}

func TestTransactionCreateOtherChannelMatchIsADuplicate(t *testing.T) {
	broker := &fakeBroker{}
	learn := &model.TransactionLearnPayload{}
	deps := Deps{Broker: broker, Messages: &fakeMessages{result: model.TransactionCreateResult{
		TransactionIDs: []uuid.UUID{uuid.New()}, Duplicate: true, ExistingSince: time.Now().Add(time.Hour), Learn: learn,
	}}}
	j, _ := newJob(t, model.TransactionCreatePayload{})
	if _, err := transactionCreate(deps)(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	var report model.PipelineReportPayload
	require.NoError(t, json.Unmarshal(broker.payload, &report))
	if report.Outcome != model.MessageOutcomeTransactionDuplicate || report.Learn != nil {
		t.Fatalf("report %+v", report)
	}
}

func TestForeignCurrencyKeepsDraftWithoutContinue(t *testing.T) {
	currency := "USD"
	broker := &fakeBroker{}
	deps := Deps{Broker: broker, Messages: &fakeMessages{result: model.TransactionCreateResult{ForeignCurrency: &currency}}}
	j, _ := newJob(t, model.TransactionCreatePayload{Entities: model.MessageEntities{Amount: 20, Currency: currency}})
	if _, err := transactionCreate(deps)(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	var report model.PipelineReportPayload
	if err := json.Unmarshal(broker.payload, &report); err != nil {
		t.Fatal(err)
	}
	r := report.Review
	if r == nil || r.Resume != nil || r.Reason != model.ReviewReasonForeignCurrency || r.Draft == nil || r.Draft.Entities.Amount != 20 || r.Draft.Entities.Currency != currency {
		t.Fatalf("review %+v", r)
	}
}

func TestTransactionCreatePossibleDuplicateSaysWhichAndKeepsADraft(t *testing.T) {
	maybe := uuid.New()
	broker := &fakeBroker{}
	deps := Deps{Broker: broker, Messages: &fakeMessages{result: model.TransactionCreateResult{PossibleDuplicateOf: &maybe}}}
	j, _ := newJob(t, model.TransactionCreatePayload{Entities: model.MessageEntities{Amount: -10}})

	if _, err := transactionCreate(deps)(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	var report model.PipelineReportPayload
	require.NoError(t, json.Unmarshal(broker.payload, &report))
	review := report.Review
	if review.Reason != model.ReviewReasonPossibleDuplicate || review.DuplicateOf == nil || *review.DuplicateOf != maybe {
		t.Fatalf("review %+v", review)
	}
	if review.Draft == nil || review.Draft.AllowDuplicate || review.Draft.Entities.Amount != -10 {
		t.Fatalf("draft %+v", review.Draft)
	}
}

// A message naming no account of the budget waits for a person to pick one;
// Continue tries the same account again.
func TestTransactionCreateUnknownAccountWaitsForAPerson(t *testing.T) {
	named := "HDFC 1234"
	broker := &fakeBroker{}
	deps := Deps{Broker: broker, Messages: &fakeMessages{result: model.TransactionCreateResult{UnknownAccount: &named}}}
	msg := model.ReceivedMessage{Source: "sms", Provider: "android", ExternalID: "m1"}
	j, budget := newJob(t, model.TransactionCreatePayload{Message: msg, Entities: model.MessageEntities{Account: named}})

	if _, err := transactionCreate(deps)(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	var report model.PipelineReportPayload
	require.NoError(t, json.Unmarshal(broker.payload, &report))
	review := report.Review
	if report.Outcome != model.MessageOutcomeNeedsReview || review == nil ||
		review.Reason != model.ReviewReasonUnknownAccount || review.Draft == nil {
		t.Fatalf("report %+v", report)
	}
	if report.Reason != `No account matches "HDFC 1234", so choose the account.` {
		t.Fatalf("reason %q", report.Reason)
	}
	var again model.TransactionCreatePayload
	require.NoError(t, json.Unmarshal(review.Resume.Payload, &again))
	if again.AllowDuplicate || again.Message.IdempotencyKey(budget) != review.Resume.IdempotencyKey ||
		review.Resume.IdempotencyKey == msg.IdempotencyKey(budget) {
		t.Fatalf("resume %+v", review.Resume)
	}
}

func TestStaleReportDoesNotQueueLearning(t *testing.T) {
	j, _ := newJob(t, model.PipelineReportPayload{Outcome: model.MessageOutcomeTransactionCreated, Learn: &model.TransactionLearnPayload{TransactionID: uuid.New()}})
	b := &fakeBroker{}
	if _, err := pipelineReport(Deps{Broker: b, Messages: &fakeMessages{stale: true}})(context.Background(), j); err != nil || b.jobType != "" {
		t.Fatalf("stale report queued %q: %v", b.jobType, err)
	}
}

// A payment into a closed account waits for a person instead of failing the job;
// Continue tries it again, for when the account was reopened.
func TestTransactionCreateClosedAccountWaitsForAPerson(t *testing.T) {
	broker := &fakeBroker{}
	deps := Deps{Broker: broker, Messages: &fakeMessages{result: model.TransactionCreateResult{ClosedAccount: "Retired wallet is closed"}}}
	msg := model.ReceivedMessage{Source: "sms", Provider: "android", ExternalID: "m1"}
	j, _ := newJob(t, model.TransactionCreatePayload{Message: msg})

	_, err := transactionCreate(deps)(context.Background(), j)
	require.NoError(t, err)
	var report model.PipelineReportPayload
	require.NoError(t, json.Unmarshal(broker.payload, &report))
	require.Equal(t, model.MessageOutcomeNeedsReview, report.Outcome)
	require.Equal(t, "Retired wallet is closed", report.Reason)
	require.Equal(t, model.ReviewReasonClosedAccount, report.Review.Reason)
	require.NotNil(t, report.Review.Draft)
	require.NotNil(t, report.Review.Resume)
}
