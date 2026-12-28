package worker

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

type enqueued struct {
	jobType string
	queue   string
	key     string
	payload []byte
}

type fakeBroker struct {
	job.Broker
	got []enqueued
	err error
}

func (b *fakeBroker) Enqueue(
	_ context.Context, jobType string, payload []byte, opts ...job.EnqueueOption,
) (job.EnqueueResult, error) {
	o, err := job.ResolveEnqueueOptions(jobType, payload, opts...)
	if err != nil {
		return job.EnqueueResult{}, err
	}
	if b.err != nil {
		return job.EnqueueResult{}, b.err
	}
	b.got = append(b.got, enqueued{jobType, o.Queue, o.IdempotencyKey, payload})
	return job.EnqueueResult{JobID: uuid.New()}, nil
}

type fakeChecker struct {
	verdict ports.TxnVerdict
	err     error
	budget  uuid.UUID
}

func (f *fakeChecker) Check(ctx context.Context, _ ports.Message) (ports.TxnVerdict, error) {
	f.budget, _ = utils.BudgetIDFromContext(ctx)
	return f.verdict, f.err
}

type fakePipeline struct {
	factory.MessagePipeline
	checker   ports.CheckTransaction
	extractor ports.ExtractTxn
	verifier  ports.Verifier
	memory    ports.MemoryLookup
	predictor ports.PredictTxn
	err       error
	// off are the steps the budget turned off
	off map[pipeline.StepID]bool
}

func (f fakePipeline) Enabled(_ context.Context, _ uuid.UUID, step pipeline.StepID) (bool, error) {
	return !f.off[step], nil
}

func (f fakePipeline) Check(context.Context, uuid.UUID) (ports.CheckTransaction, error) {
	return f.checker, f.err
}

func (f fakePipeline) Extract(context.Context, uuid.UUID) (ports.ExtractTxn, error) {
	return f.extractor, f.err
}

func (f fakePipeline) Verify(context.Context, uuid.UUID) (ports.Verifier, error) {
	return f.verifier, f.err
}

func (f fakePipeline) Lookup(context.Context, uuid.UUID) (ports.MemoryLookup, error) {
	return f.memory, f.err
}

func (f fakePipeline) Predict(context.Context, uuid.UUID) (ports.PredictTxn, error) {
	return f.predictor, f.err
}

type fakeVerifier struct {
	valid bool
	err   error
}

func (f fakeVerifier) Verify(context.Context, ports.Message, ports.ExtractedEntities) (ports.VerifyResult, error) {
	return ports.VerifyResult{Valid: f.valid}, f.err
}

type fakeExtractor struct {
	err    error
	bill   model.BillNotice
	refund model.RefundRead
}

func (f fakeExtractor) Extract(context.Context, ports.Message) (ports.ExtractedEntities, error) {
	return ports.ExtractedEntities{Merchant: "Cafe", Amount: 120, Timestamp: time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC)}, f.err
}

func (f fakeExtractor) ExtractBill(context.Context, ports.Message) (model.BillNotice, error) {
	return f.bill, f.err
}

func (f fakeExtractor) ExtractRefund(context.Context, ports.Message) (model.RefundRead, error) {
	return f.refund, f.err
}

type fakeMemory struct {
	found bool
	err   error
}

func (f fakeMemory) Lookup(context.Context, ports.Message, ports.ExtractedEntities) (ports.PredictionResult, bool, error) {
	return ports.PredictionResult{PayeeName: "Cafe", CategoryName: "Food"}, f.found, f.err
}

type fakePredictor struct {
	category string
	err      error
}

func (f fakePredictor) Predict(context.Context, ports.Message, ports.ExtractedEntities) (ports.PredictionResult, error) {
	return ports.PredictionResult{PayeeName: "Cafe", CategoryName: f.category}, f.err
}

// readEntities are details a transaction can be made from.
var readEntities = model.MessageEntities{Merchant: "Cafe", Amount: 120, Date: time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC)}

var debitVerdict = model.MessageVerdict{IsTransaction: true, Type: "debit"}

var testMessage = model.ReceivedMessage{Source: "email", Provider: "gmail", ExternalID: "m1", Body: "spent 120"}

func newJob(t *testing.T, payload any) (*job.Job, uuid.UUID) {
	t.Helper()
	p, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	budget := uuid.New()
	// The first of three attempts, like a fresh job.
	return &job.Job{ID: uuid.New(), Type: "test", BudgetID: &budget, Payload: p, Attempt: 1, MaxAttempts: 3}, budget
}

// runStep runs a step on a fresh job and returns the jobs it queued.
func runStep(
	t *testing.T, step func(MessageDeps) jobrunner.HandlerFunc, deps MessageDeps, payload any,
) []enqueued {
	t.Helper()
	broker := &fakeBroker{}
	deps.Broker = broker
	j, _ := newJob(t, payload)
	if _, err := step(deps)(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	return broker.got
}

func decode[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestRouting(t *testing.T) {
	entities := model.MessageEntitiesPayload{Message: testMessage, Verdict: debitVerdict, Entities: readEntities}
	extract := model.MessageExtractPayload{Message: testMessage}
	off := func(steps ...pipeline.StepID) map[pipeline.StepID]bool {
		out := map[pipeline.StepID]bool{}
		for _, step := range steps {
			out[step] = true
		}
		return out
	}
	transaction := &fakeChecker{verdict: ports.TxnVerdict{IsTransaction: true}}
	food := fakePredictor{category: "Food"}

	tests := []struct {
		name     string
		handler  func(MessageDeps) jobrunner.HandlerFunc
		pipeline fakePipeline
		payload  any
		wantType string
		outcome  model.MessageOutcome // set when the message is reported
	}{
		{"transaction goes to extract", messageReceived,
			fakePipeline{checker: transaction}, testMessage, model.JobTypeMessageExtract, ""},
		{"not a transaction is reported", messageReceived,
			fakePipeline{checker: &fakeChecker{}}, testMessage,
			model.JobTypePipelineReport, model.MessageOutcomeNotTransaction},
		{"extract goes to verify", messageExtract,
			fakePipeline{extractor: fakeExtractor{}}, extract, model.JobTypeMessageVerify, ""},
		{"continuing a contradictory bill verdict extracts a transaction", messageExtract,
			fakePipeline{extractor: fakeExtractor{}}, model.MessageExtractPayload{
				Message: testMessage, Verdict: model.MessageVerdict{MessageType: model.BillMessageType, IsTransaction: true},
			}, model.JobTypeMessageVerify, ""},
		{"continuing a contradictory refund verdict extracts a transaction", messageExtract,
			fakePipeline{extractor: fakeExtractor{}}, model.MessageExtractPayload{
				Message: testMessage, Verdict: model.MessageVerdict{MessageType: model.RefundMessageType, IsTransaction: true},
			}, model.JobTypeMessageVerify, ""},
		{"valid goes to lookup", messageVerify,
			fakePipeline{verifier: fakeVerifier{valid: true}}, entities, model.JobTypeMessageLookup, ""},
		{"invalid is reported", messageVerify,
			fakePipeline{verifier: fakeVerifier{}}, entities,
			model.JobTypePipelineReport, model.MessageOutcomeNeedsReview},
		{"memory hit creates the transaction", messageLookup,
			fakePipeline{memory: fakeMemory{found: true}}, entities, model.JobTypeTransactionCreate, ""},
		{"memory miss goes to predict", messageLookup,
			fakePipeline{memory: fakeMemory{}}, entities, model.JobTypeMessagePredict, ""},
		{"prediction creates the transaction", messagePredict,
			fakePipeline{predictor: food}, entities, model.JobTypeTransactionCreate, ""},
		{"no category is parked", messagePredict,
			fakePipeline{predictor: fakePredictor{}}, entities,
			model.JobTypePipelineReport, model.MessageOutcomeNeedsReview},
		{"verify off: extract goes to lookup", messageExtract,
			fakePipeline{extractor: fakeExtractor{}, off: off(pipeline.StepVerify)}, extract,
			model.JobTypeMessageLookup, ""},
		{"verify and lookup off: extract goes to predict", messageExtract,
			fakePipeline{extractor: fakeExtractor{}, off: off(pipeline.StepVerify, pipeline.StepLookup)}, extract,
			model.JobTypeMessagePredict, ""},
		{"a verify job queued before it was turned off passes on", messageVerify,
			fakePipeline{verifier: fakeVerifier{}, off: off(pipeline.StepVerify)}, entities,
			model.JobTypeMessageLookup, ""},
		{"predict off: a memory miss is parked", messageLookup,
			fakePipeline{memory: fakeMemory{}, off: off(pipeline.StepPredict)}, entities,
			model.JobTypePipelineReport, model.MessageOutcomeNeedsReview},
		{"predict off: a predict job is parked", messagePredict,
			fakePipeline{predictor: food, off: off(pipeline.StepPredict)}, entities,
			model.JobTypePipelineReport, model.MessageOutcomeNeedsReview},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &fakeBroker{}
			j, budget := newJob(t, tt.payload)
			raw, err := tt.handler(MessageDeps{Broker: b, Pipeline: tt.pipeline})(context.Background(), j)
			if err != nil {
				t.Fatal(err)
			}
			if len(b.got) != 1 {
				t.Fatalf("queued %d jobs", len(b.got))
			}
			wantQueue := model.QueueCipher
			if tt.wantType == model.JobTypePipelineReport || tt.wantType == model.JobTypeTransactionCreate {
				wantQueue = model.QueuePennywise
			}
			got := b.got[0]
			if got.jobType != tt.wantType || got.queue != wantQueue {
				t.Fatalf("queued %s on %s", got.jobType, got.queue)
			}
			if want := testMessage.IdempotencyKey(budget); got.key != want {
				t.Fatalf("key %q, want %q", got.key, want)
			}

			res := decode[model.MessageStepResult](t, raw)
			if res.NextJobType != tt.wantType || res.NextJobID == nil || res.Outcome != tt.outcome {
				t.Fatalf("result %+v", res)
			}
		})
	}
}

func TestPortFailures(t *testing.T) {
	boom := errors.New("boom")
	entities := model.MessageEntitiesPayload{Message: testMessage}

	tests := []struct {
		name    string
		handler jobrunner.HandlerFunc
		payload any
		code    errs.Code
	}{
		{"check", messageReceived(MessageDeps{Pipeline: fakePipeline{checker: &fakeChecker{err: boom}}}), testMessage, errs.CodeMessageCheckFailed},
		{"extract", messageExtract(MessageDeps{Pipeline: fakePipeline{extractor: fakeExtractor{err: boom}}}), model.MessageExtractPayload{}, errs.CodeMessageExtractFailed},
		{"verify", messageVerify(MessageDeps{Pipeline: fakePipeline{verifier: fakeVerifier{err: boom}}}), entities, errs.CodeMessageVerifyFailed},
		{"lookup", messageLookup(MessageDeps{Pipeline: fakePipeline{memory: fakeMemory{err: boom}}}), entities, errs.CodeMessageLookupFailed},
		{"predict", messagePredict(MessageDeps{Pipeline: fakePipeline{predictor: fakePredictor{err: boom}}}), entities, errs.CodeMessagePredictFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			j, _ := newJob(t, tt.payload)
			if _, err := tt.handler(context.Background(), j); !errs.HasCode(err, tt.code) || !errors.Is(err, boom) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestBadJobs(t *testing.T) {
	deps := MessageDeps{Broker: &fakeBroker{}, Pipeline: fakePipeline{checker: &fakeChecker{}}}

	j, _ := newJob(t, testMessage)
	j.BudgetID = nil
	if _, err := messageReceived(deps)(context.Background(), j); !errs.HasCode(err, errs.CodeJobInvalidPayload) {
		t.Fatalf("no budget: %v", err)
	}

	j, _ = newJob(t, testMessage)
	j.Payload = []byte("nope")
	if _, err := messageReceived(deps)(context.Background(), j); !errs.HasCode(err, errs.CodeJobInvalidPayload) {
		t.Fatalf("bad payload: %v", err)
	}
}

func TestEnqueueFailureIsRetried(t *testing.T) {
	checker := &fakeChecker{verdict: ports.TxnVerdict{IsTransaction: true}}
	deps := MessageDeps{Broker: &fakeBroker{err: errors.New("down")}, Pipeline: fakePipeline{checker: checker}}
	j, budget := newJob(t, testMessage)

	_, err := messageReceived(deps)(context.Background(), j)
	if !errs.HasCode(err, errs.CodeJobEnqueueFailed) {
		t.Fatalf("got %v", err)
	}
	if checker.budget != budget {
		t.Fatalf("port saw budget %s, want %s", checker.budget, budget)
	}
}

func TestStepStoresItsOutput(t *testing.T) {
	deps := MessageDeps{Broker: &fakeBroker{}, Pipeline: fakePipeline{verifier: fakeVerifier{valid: true}}}
	j, _ := newJob(t, model.MessageEntitiesPayload{Message: testMessage})
	raw, err := messageVerify(deps)(context.Background(), j)
	if err != nil {
		t.Fatal(err)
	}
	got := decode[struct {
		Output      ports.VerifyResult `json:"output"`
		NextJobType string             `json:"nextJobType"`
	}](t, raw)
	if !got.Output.Valid || got.NextJobType != model.JobTypeMessageLookup {
		t.Fatalf("result = %s", raw)
	}
}

func decodeReport(t *testing.T, payload []byte) model.PipelineReportPayload {
	t.Helper()
	return decode[model.PipelineReportPayload](t, payload)
}

var readsStatement = fakePipeline{
	checker: &fakeChecker{verdict: ports.TxnVerdict{MessageType: ports.StatementMessageType}},
}

func TestBillGoesToUpcomingBills(t *testing.T) {
	msg := testMessage
	msg.Source, msg.SenderVerified = "email", new(true)
	msg.Subject = "Pay Rs. 1,200 by 28 December"
	msg.Body = "Your electricity bill of Rs. 1,840.50 is due on 28-12-2026."
	readsBill := &fakeChecker{verdict: ports.TxnVerdict{MessageType: ports.BillMessageType}}
	bill := model.BillNotice{Biller: "Tata Power", Amount: 1840.5, DueDate: "2026-12-28"}
	for name, tc := range map[string]struct {
		bill    model.BillNotice
		outcome model.MessageOutcome
	}{
		"a clear bill":               {bill, model.MessageOutcomeBill},
		"an amount in the subject":   {model.BillNotice{Biller: "Tata Power", Amount: 1200, DueDate: "2026-12-28"}, model.MessageOutcomeBill},
		"no due date":                {model.BillNotice{Biller: "Tata Power", Amount: 1840.5}, model.MessageOutcomeBill},
		"an amount it doesn't state": {model.BillNotice{Biller: "Tata Power", Amount: 999, DueDate: "2026-12-28"}, model.MessageOutcomeBill},
		"nothing to go on":           {model.BillNotice{DueDate: "2026-12-28"}, model.MessageOutcomeNotTransaction},
	} {
		t.Run(name, func(t *testing.T) {
			deps := MessageDeps{Pipeline: fakePipeline{checker: readsBill, extractor: fakeExtractor{bill: tc.bill}}}
			checked := runStep(t, messageReceived, deps, msg)
			if len(checked) != 1 || checked[0].jobType != model.JobTypeMessageExtract {
				t.Fatalf("check queued %+v", checked)
			}
			got := runStep(t, messageExtract, deps, decode[model.MessageExtractPayload](t, checked[0].payload))
			if outcome := decodeReport(t, got[len(got)-1].payload).Outcome; outcome != tc.outcome {
				t.Errorf("outcome = %s, want %s", outcome, tc.outcome)
			}
			if saved := got[0].jobType == model.JobTypeBillSave; saved != (tc.outcome == model.MessageOutcomeBill) {
				t.Errorf("queued %+v", got)
			}
		})
	}

	msg.SenderVerified = new(false)
	got := runStep(t, messageReceived, MessageDeps{Pipeline: fakePipeline{checker: readsBill}}, msg)
	if got[0].jobType != model.JobTypePipelineReport {
		t.Errorf("an unverified sender's bill was read: %+v", got)
	}
}

func TestModelsReadTheSubject(t *testing.T) {
	msg := toPortMessage(model.ReceivedMessage{Source: "email", Subject: " Bill due\n 15 Jan ", Body: "<p>Rs. 450</p>"})
	if msg.Text() != "Subject: Bill due 15 Jan\n\nRs. 450" || msg.Body != "Rs. 450" {
		t.Fatalf("got %q, body %q", msg.Text(), msg.Body)
	}
	if sms := toPortMessage(model.ReceivedMessage{Source: "sms", Body: "Rs. 450 debited"}); sms.Text() != sms.Body {
		t.Fatalf("a message without a subject changed: %q", sms.Text())
	}
}

func TestCheckParksWhenItDisagreesWithItself(t *testing.T) {
	sure := 0.95
	for name, tt := range map[string]struct {
		verdict ports.TxnVerdict
		parks   bool
	}{
		"a transaction that isn't one": {ports.TxnVerdict{MessageType: ports.TransactionMessageType, Confidence: &sure}, true},
		"a receipt that is one":        {ports.TxnVerdict{MessageType: ports.ReceiptMessageType, IsTransaction: true, Confidence: &sure}, true},
		"a transaction":                {ports.TxnVerdict{MessageType: ports.TransactionMessageType, IsTransaction: true, Confidence: &sure}, false},
		"a receipt":                    {ports.TxnVerdict{MessageType: ports.ReceiptMessageType, Confidence: &sure}, false},
		"no kind given":                {ports.TxnVerdict{IsTransaction: true, Confidence: &sure}, false},
	} {
		t.Run(name, func(t *testing.T) {
			b := &fakeBroker{}
			j, _ := newJob(t, testMessage)
			_, err := messageReceived(MessageDeps{Broker: b, ParkLowConfidence: true, Pipeline: fakePipeline{checker: &fakeChecker{verdict: tt.verdict}}})(context.Background(), j)
			if err != nil {
				t.Fatal(err)
			}
			parked := b.got[0].jobType == model.JobTypePipelineReport && decodeReport(t, b.got[0].payload).Outcome == model.MessageOutcomeNeedsReview
			if parked != tt.parks {
				t.Fatalf("parked = %v, want %v", parked, tt.parks)
			}
		})
	}
}

func TestMessageMismatch(t *testing.T) {
	read := model.MessageEntities{Account: "7788", Amount: -640, Date: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)}
	for name, tt := range map[string]struct {
		source, body string
		ok           bool
	}{
		"sms":                {model.MessageSourceSMS, "Sent Rs.640.00 From A/C *7788 On 21/12/26", true},
		"another amount":     {model.MessageSourceSMS, "Sent Rs.64.00 From A/C *7788 On 21/12/26", false},
		"another day":        {model.MessageSourceSMS, "Sent Rs.640.00 From A/C *7788 On 22/12/26", false},
		"no date to compare": {model.MessageSourceSMS, "Sent Rs.640.00 From A/C *7788", true},
		"email, another day": {model.MessageSourceEmail, "Rs.640.00 debited from account 7788 on 20 Dec, 2026", false},
		"sms, wrong day":     {model.MessageSourceSMS, "Rs.640.00 has been debited from account 7788 on 23-12-26. Reference number is 612345678913.", false},
		"typed in":           {model.MessageSourceAPI, "lunch, six hundred and forty", true},
	} {
		if why := messageMismatch(model.ReceivedMessage{Source: tt.source, Body: tt.body}, read); (why == "") != tt.ok {
			t.Errorf("%s: %q", name, why)
		}
	}
}

// A server that is off isn't a failed attempt: the job waits, up to two days,
// and only then goes to Review.
func TestStepWaitsForTheServer(t *testing.T) {
	off := errs.New(errs.CodeAIModelUnreachable, "off")
	run := func(age time.Duration) (*fakeBroker, error) {
		b := &fakeBroker{}
		j, _ := newJob(t, testMessage)
		j.Attempt, j.MaxAttempts, j.CreatedAt = 3, 3, time.Now().Add(-age)
		_, err := messageReceived(MessageDeps{Broker: b, Pipeline: fakePipeline{checker: &fakeChecker{err: off}}})(context.Background(), j)
		return b, err
	}
	b, err := run(47 * time.Hour)
	if !errs.HasCode(err, errs.CodeAIModelUnreachable) || len(b.got) != 0 {
		t.Fatalf("err = %v, queued %+v", err, b.got)
	}
	b, err = run(49 * time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if report := decodeReport(t, b.got[0].payload); report.Outcome != model.MessageOutcomeNeedsReview {
		t.Fatalf("report %+v", report)
	}
}
