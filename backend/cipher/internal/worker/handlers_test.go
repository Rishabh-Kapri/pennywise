package worker

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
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

func TestRouting(t *testing.T) {
	entities := model.MessageEntitiesPayload{Message: testMessage, Verdict: debitVerdict, Entities: readEntities}
	extract := model.MessageExtractPayload{Message: testMessage}

	tests := []struct {
		name      string
		handler   func(WorkerDeps) jobrunner.HandlerFunc
		deps      WorkerDeps
		payload   any
		wantType  string
		wantQueue string
		outcome   model.MessageOutcome
	}{
		{
			name:      "transaction goes to extract",
			handler:   messageReceived,
			deps:      WorkerDeps{Pipeline: fakePipeline{checker: &fakeChecker{verdict: ports.TxnVerdict{IsTransaction: true}}}},
			payload:   testMessage,
			wantType:  model.JobTypeMessageExtract,
			wantQueue: model.QueueCipher,
		},
		{
			name:      "not a transaction is reported",
			handler:   messageReceived,
			deps:      WorkerDeps{Pipeline: fakePipeline{checker: &fakeChecker{}}},
			payload:   testMessage,
			wantType:  model.JobTypePipelineReport,
			wantQueue: model.QueuePennywise,
			outcome:   model.MessageOutcomeNotTransaction,
		},
		{
			name:      "extract goes to verify",
			handler:   messageExtract,
			deps:      WorkerDeps{Pipeline: fakePipeline{extractor: fakeExtractor{}}},
			payload:   extract,
			wantType:  model.JobTypeMessageVerify,
			wantQueue: model.QueueCipher,
		},
		{
			name:      "valid goes to lookup",
			handler:   messageVerify,
			deps:      WorkerDeps{Pipeline: fakePipeline{verifier: fakeVerifier{valid: true}}},
			payload:   entities,
			wantType:  model.JobTypeMessageLookup,
			wantQueue: model.QueueCipher,
		},
		{
			name:      "invalid is reported",
			handler:   messageVerify,
			deps:      WorkerDeps{Pipeline: fakePipeline{verifier: fakeVerifier{}}},
			payload:   entities,
			wantType:  model.JobTypePipelineReport,
			wantQueue: model.QueuePennywise,
			outcome:   model.MessageOutcomeNeedsReview,
		},
		{
			name:      "memory hit creates the transaction",
			handler:   messageLookup,
			deps:      WorkerDeps{Pipeline: fakePipeline{memory: fakeMemory{found: true}}},
			payload:   entities,
			wantType:  model.JobTypeTransactionCreate,
			wantQueue: model.QueuePennywise,
		},
		{
			name:      "memory miss goes to predict",
			handler:   messageLookup,
			deps:      WorkerDeps{Pipeline: fakePipeline{memory: fakeMemory{}}},
			payload:   entities,
			wantType:  model.JobTypeMessagePredict,
			wantQueue: model.QueueCipher,
		},
		{
			name:      "prediction creates the transaction",
			handler:   messagePredict,
			deps:      WorkerDeps{Pipeline: fakePipeline{predictor: fakePredictor{category: "Food"}}},
			payload:   entities,
			wantType:  model.JobTypeTransactionCreate,
			wantQueue: model.QueuePennywise,
		},
		{
			name:    "verify off: extract goes to lookup",
			handler: messageExtract,
			deps: WorkerDeps{Pipeline: fakePipeline{
				extractor: fakeExtractor{}, off: map[pipeline.StepID]bool{pipeline.StepVerify: true},
			}},
			payload:   extract,
			wantType:  model.JobTypeMessageLookup,
			wantQueue: model.QueueCipher,
		},
		{
			name:    "verify and lookup off: extract goes to predict",
			handler: messageExtract,
			deps: WorkerDeps{Pipeline: fakePipeline{
				extractor: fakeExtractor{},
				off:       map[pipeline.StepID]bool{pipeline.StepVerify: true, pipeline.StepLookup: true},
			}},
			payload:   extract,
			wantType:  model.JobTypeMessagePredict,
			wantQueue: model.QueueCipher,
		},
		{
			name:    "a verify job queued before it was turned off passes on",
			handler: messageVerify,
			deps: WorkerDeps{Pipeline: fakePipeline{
				verifier: fakeVerifier{}, off: map[pipeline.StepID]bool{pipeline.StepVerify: true},
			}},
			payload:   entities,
			wantType:  model.JobTypeMessageLookup,
			wantQueue: model.QueueCipher,
		},
		{
			name:    "predict off: a memory miss is parked",
			handler: messageLookup,
			deps: WorkerDeps{Pipeline: fakePipeline{
				memory: fakeMemory{}, off: map[pipeline.StepID]bool{pipeline.StepPredict: true},
			}},
			payload:   entities,
			wantType:  model.JobTypePipelineReport,
			wantQueue: model.QueuePennywise,
			outcome:   model.MessageOutcomeNeedsReview,
		},
		{
			name:    "predict off: a predict job is parked",
			handler: messagePredict,
			deps: WorkerDeps{Pipeline: fakePipeline{
				predictor: fakePredictor{category: "Food"}, off: map[pipeline.StepID]bool{pipeline.StepPredict: true},
			}},
			payload:   entities,
			wantType:  model.JobTypePipelineReport,
			wantQueue: model.QueuePennywise,
			outcome:   model.MessageOutcomeNeedsReview,
		},
		{
			name:      "no category is parked",
			handler:   messagePredict,
			deps:      WorkerDeps{Pipeline: fakePipeline{predictor: fakePredictor{}}},
			payload:   entities,
			wantType:  model.JobTypePipelineReport,
			wantQueue: model.QueuePennywise,
			outcome:   model.MessageOutcomeNeedsReview,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &fakeBroker{}
			tt.deps.Broker = b
			j, budget := newJob(t, tt.payload)

			raw, err := tt.handler(tt.deps)(context.Background(), j)
			if err != nil {
				t.Fatal(err)
			}
			if len(b.got) != 1 {
				t.Fatalf("queued %d jobs", len(b.got))
			}
			got := b.got[0]
			if got.jobType != tt.wantType || got.queue != tt.wantQueue {
				t.Fatalf("queued %s on %s", got.jobType, got.queue)
			}
			if want := testMessage.IdempotencyKey(budget); got.key != want {
				t.Fatalf("key %q, want %q", got.key, want)
			}

			var res model.MessageStepResult
			if err := json.Unmarshal(raw, &res); err != nil {
				t.Fatal(err)
			}
			if res.NextJobType != tt.wantType || res.NextJobID == nil || res.Outcome != tt.outcome {
				t.Fatalf("result %+v", res)
			}
		})
	}
}

func TestPredictionSource(t *testing.T) {
	for name, tc := range map[string]struct {
		handler func(WorkerDeps) jobrunner.HandlerFunc
		deps    WorkerDeps
		want    model.MessagePredictionSource
	}{
		"memory":    {messageLookup, WorkerDeps{Pipeline: fakePipeline{memory: fakeMemory{found: true}}}, model.MessagePredictionMemory},
		"predictor": {messagePredict, WorkerDeps{Pipeline: fakePipeline{predictor: fakePredictor{category: "Food"}}}, model.MessagePredictionPredictor},
	} {
		t.Run(name, func(t *testing.T) {
			b := &fakeBroker{}
			tc.deps.Broker = b
			j, _ := newJob(t, model.MessageEntitiesPayload{Message: testMessage, Verdict: debitVerdict, Entities: readEntities})
			if _, err := tc.handler(tc.deps)(context.Background(), j); err != nil {
				t.Fatal(err)
			}
			var p model.TransactionCreatePayload
			if err := json.Unmarshal(b.got[0].payload, &p); err != nil {
				t.Fatal(err)
			}
			if p.Prediction.Source != tc.want || p.Prediction.CategoryName != "Food" {
				t.Fatalf("%+v", p.Prediction)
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
		{"check", messageReceived(WorkerDeps{Pipeline: fakePipeline{checker: &fakeChecker{err: boom}}}), testMessage, errs.CodeMessageCheckFailed},
		{"extract", messageExtract(WorkerDeps{Pipeline: fakePipeline{extractor: fakeExtractor{err: boom}}}), model.MessageExtractPayload{}, errs.CodeMessageExtractFailed},
		{"verify", messageVerify(WorkerDeps{Pipeline: fakePipeline{verifier: fakeVerifier{err: boom}}}), entities, errs.CodeMessageVerifyFailed},
		{"lookup", messageLookup(WorkerDeps{Pipeline: fakePipeline{memory: fakeMemory{err: boom}}}), entities, errs.CodeMessageLookupFailed},
		{"predict", messagePredict(WorkerDeps{Pipeline: fakePipeline{predictor: fakePredictor{err: boom}}}), entities, errs.CodeMessagePredictFailed},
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
	deps := WorkerDeps{Broker: &fakeBroker{}, Pipeline: fakePipeline{checker: &fakeChecker{}}}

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
	deps := WorkerDeps{Broker: &fakeBroker{err: errors.New("down")}, Pipeline: fakePipeline{checker: checker}}
	j, budget := newJob(t, testMessage)

	_, err := messageReceived(deps)(context.Background(), j)
	if !errs.HasCode(err, errs.CodeJobEnqueueFailed) {
		t.Fatalf("got %v", err)
	}
	if checker.budget != budget {
		t.Fatalf("port saw budget %s, want %s", checker.budget, budget)
	}
}

func TestToPortMessageTurnsEmailHTMLIntoText(t *testing.T) {
	got := toPortMessage(model.ReceivedMessage{Source: "email", Body: "<html><body><p>Rs. 450 debited</p></body></html>"})
	if got.Body != "Rs. 450 debited" {
		t.Fatalf("email body = %q", got.Body)
	}
	sms := toPortMessage(model.ReceivedMessage{Source: "sms", Body: "a <b> c"})
	if sms.Body != "a <b> c" {
		t.Fatalf("sms body = %q", sms.Body)
	}
}

func TestStepStoresItsOutput(t *testing.T) {
	broker := &fakeBroker{}
	deps := WorkerDeps{Broker: broker, Pipeline: fakePipeline{verifier: fakeVerifier{valid: true}}}
	j, _ := newJob(t, model.MessageEntitiesPayload{Message: testMessage})

	raw, err := messageVerify(deps)(context.Background(), j)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Output      ports.VerifyResult `json:"output"`
		NextJobType string             `json:"nextJobType"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !got.Output.Valid || got.NextJobType != model.JobTypeMessageLookup {
		t.Fatalf("result = %s", raw)
	}
}

func decodeReport(t *testing.T, payload json.RawMessage) model.PipelineReportPayload {
	t.Helper()
	var report model.PipelineReportPayload
	if err := json.Unmarshal(payload, &report); err != nil {
		t.Fatal(err)
	}
	return report
}

func TestCheckParksLowConfidence(t *testing.T) {
	low := 0.55
	for name, isTransaction := range map[string]bool{"unsure yes": true, "unsure no": false} {
		t.Run(name, func(t *testing.T) {
			b := &fakeBroker{}
			checker := &fakeChecker{verdict: ports.TxnVerdict{IsTransaction: isTransaction, Type: "debit", Confidence: &low}}
			deps := WorkerDeps{Broker: b, ParkLowConfidence: true, Pipeline: fakePipeline{checker: checker}}
			j, budget := newJob(t, testMessage)

			if _, err := messageReceived(deps)(context.Background(), j); err != nil {
				t.Fatal(err)
			}
			if len(b.got) != 1 || b.got[0].jobType != model.JobTypePipelineReport || b.got[0].queue != model.QueuePennywise {
				t.Fatalf("queued %+v", b.got)
			}
			report := decodeReport(t, b.got[0].payload)
			if report.Outcome != model.MessageOutcomeNeedsReview || report.Review == nil || report.Review.Step != "check" {
				t.Fatalf("report %+v", report)
			}

			resume := report.Review.Resume
			if resume == nil || resume.JobType != model.JobTypeMessageExtract || resume.Queue != model.QueueCipher {
				t.Fatalf("resume %+v", resume)
			}
			if resume.IdempotencyKey == testMessage.IdempotencyKey(budget) {
				t.Fatal("the resumed run shares keys with the parked one, so its report would be dropped")
			}
			var payload model.MessageExtractPayload
			if err := json.Unmarshal(resume.Payload, &payload); err != nil {
				t.Fatal(err)
			}
			if !payload.Verdict.IsTransaction || payload.Message.IdempotencyKey(budget) != resume.IdempotencyKey {
				t.Fatalf("resume payload %+v", payload)
			}
		})
	}
}

func TestCheckConfidenceGate(t *testing.T) {
	low, high := 0.55, 0.95
	tests := []struct {
		name          string
		park          bool
		isTransaction bool
		confidence    *float64
		want          string
	}{
		{"logged only until parking is on", false, true, &low, model.JobTypeMessageExtract},
		{"confident yes", true, true, &high, model.JobTypeMessageExtract},
		{"confident no", true, false, &high, model.JobTypePipelineReport},
		{"a no without a score ends the message", true, false, nil, model.JobTypePipelineReport},
		{"a yes without a score goes on", true, true, nil, model.JobTypeMessageExtract},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &fakeBroker{}
			checker := &fakeChecker{verdict: ports.TxnVerdict{IsTransaction: tt.isTransaction, Confidence: tt.confidence}}
			deps := WorkerDeps{Broker: b, ParkLowConfidence: tt.park, Pipeline: fakePipeline{checker: checker}}
			j, _ := newJob(t, testMessage)
			if _, err := messageReceived(deps)(context.Background(), j); err != nil {
				t.Fatal(err)
			}
			if b.got[0].jobType != tt.want {
				t.Fatalf("queued %s, want %s", b.got[0].jobType, tt.want)
			}
			if b.got[0].jobType == model.JobTypePipelineReport &&
				decodeReport(t, b.got[0].payload).Outcome != model.MessageOutcomeNotTransaction {
				t.Fatalf("report %s", b.got[0].payload)
			}
		})
	}
}

type resultVerifier struct{ res ports.VerifyResult }

func (f resultVerifier) Verify(context.Context, ports.Message, ports.ExtractedEntities) (ports.VerifyResult, error) {
	return f.res, nil
}

func TestVerifyAddsWhatItRead(t *testing.T) {
	b := &fakeBroker{}
	deps := WorkerDeps{Broker: b, Pipeline: fakePipeline{verifier: resultVerifier{ports.VerifyResult{
		Valid: true, Confidence: 0.99, Channel: "UPI", VPA: "shop@oksbi", Ref: "900000000001", Account: "1111",
	}}}}
	j, _ := newJob(t, model.MessageEntitiesPayload{Message: testMessage, Entities: model.MessageEntities{Amount: 10, Date: time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC)}})

	if _, err := messageVerify(deps)(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	var next model.MessageEntitiesPayload
	if err := json.Unmarshal(b.got[0].payload, &next); err != nil {
		t.Fatal(err)
	}
	e := next.Entities
	if e.Channel != "UPI" || e.VPA != "shop@oksbi" || e.Ref != "900000000001" || e.Account != "1111" {
		t.Fatalf("entities %+v", e)
	}
}

func TestVerifyKeepsAnExtractedAccount(t *testing.T) {
	b := &fakeBroker{}
	deps := WorkerDeps{Broker: b, Pipeline: fakePipeline{verifier: resultVerifier{ports.VerifyResult{Valid: true, Confidence: 0.99, Account: "2222"}}}}
	j, _ := newJob(t, model.MessageEntitiesPayload{Message: testMessage, Entities: model.MessageEntities{Account: "1111"}})
	if _, err := messageVerify(deps)(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	var next model.MessageEntitiesPayload
	if err := json.Unmarshal(b.got[0].payload, &next); err != nil {
		t.Fatal(err)
	}
	if next.Entities.Account != "1111" {
		t.Fatalf("account %q", next.Entities.Account)
	}
}

func TestVerifyParks(t *testing.T) {
	date := time.Date(2026, 10, 7, 0, 0, 0, 0, time.UTC)
	complete := model.MessageEntities{Account: "1111", Merchant: "Shop", Amount: 10, Date: date}
	tests := []struct {
		name       string
		park       bool
		res        ports.VerifyResult
		entities   model.MessageEntities
		wantResume bool
	}{
		{"details don't match, parking off", false, ports.VerifyResult{Confidence: 0.2}, complete, true},
		{"unsure match", true, ports.VerifyResult{Valid: true, Confidence: 0.6}, complete, true},
		{"nothing to continue with: no amount", false, ports.VerifyResult{}, model.MessageEntities{Account: "1111", Date: date}, false},
		{"nothing to continue with: no date", false, ports.VerifyResult{}, model.MessageEntities{Account: "1111", Amount: 10}, false},
		{"nothing to continue with: no account", false, ports.VerifyResult{}, model.MessageEntities{Amount: 10, Date: date}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &fakeBroker{}
			deps := WorkerDeps{Broker: b, ParkLowConfidence: tt.park, Pipeline: fakePipeline{verifier: resultVerifier{tt.res}}}
			j, _ := newJob(t, model.MessageEntitiesPayload{Message: testMessage, Entities: tt.entities})
			if _, err := messageVerify(deps)(context.Background(), j); err != nil {
				t.Fatal(err)
			}
			report := decodeReport(t, b.got[0].payload)
			if report.Outcome != model.MessageOutcomeNeedsReview || report.Review == nil || report.Reason == "" {
				t.Fatalf("report %+v", report)
			}
			if report.Review.Step != "verify" || report.Review.Entities == nil || len(report.Review.Unsure) == 0 {
				t.Fatalf("review %+v", report.Review)
			}
			if got := report.Review.Resume != nil; got != tt.wantResume {
				t.Fatalf("resume = %v, want %v", got, tt.wantResume)
			}
			if tt.wantResume && report.Review.Resume.JobType != model.JobTypeMessageLookup {
				t.Fatalf("resume %+v", report.Review.Resume)
			}
		})
	}
}

func TestVerifyLowConfidenceOnlyLogsUntilParkingIsOn(t *testing.T) {
	b := &fakeBroker{}
	deps := WorkerDeps{Broker: b, Pipeline: fakePipeline{verifier: resultVerifier{ports.VerifyResult{Valid: true, Confidence: 0.6}}}}
	j, _ := newJob(t, model.MessageEntitiesPayload{Message: testMessage})
	if _, err := messageVerify(deps)(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	if b.got[0].jobType != model.JobTypeMessageLookup {
		t.Fatalf("queued %s", b.got[0].jobType)
	}
}

func TestMessageSourceComesFromEntities(t *testing.T) {
	msg := model.ReceivedMessage{Source: "sms", Body: "any wording at all"}
	when := time.Date(2026, 10, 7, 10, 30, 0, 0, time.UTC)
	got := messageSource(msg, model.MessageEntities{
		Account: "XX1234 5678", Merchant: "Blue Tokai", Amount: -450.5, Date: when, Currency: "inr",
		Channel: "UPI", VPA: "shop@oksbi", Ref: "900000000001",
	}, model.MessageVerdict{Type: "debit"})

	if got.Kind != "SMS" || got.Text != msg.Body || got.Channel != "UPI" || got.Merchant != "SHOP@OKSBI" ||
		got.VPA != "shop@oksbi" || got.Ref != "900000000001" || got.AccountHint != "5678" ||
		got.Direction != "DEBIT" || got.Amount != "450.50" || got.Currency != "INR" {
		t.Fatalf("source %+v", got)
	}
	if got.OccurredOn == nil || got.OccurredAt == nil {
		t.Fatalf("dates %v %v", got.OccurredOn, got.OccurredAt)
	}
}

func TestMessageSourceLeavesUnknownsBlank(t *testing.T) {
	got := messageSource(model.ReceivedMessage{Source: "api", Body: "text"}, model.MessageEntities{
		Merchant: "Shop", Currency: "dollars", Date: time.Date(2026, 10, 7, 0, 0, 0, 0, time.UTC),
	}, model.MessageVerdict{Type: "none"})
	if got.Kind != "" || got.Channel != "" || got.Direction != "" || got.Amount != "" || got.Currency != "" || got.OccurredAt != nil {
		t.Fatalf("source %+v", got)
	}
}

func TestDisplayTextKeepsLineBreaks(t *testing.T) {
	msg := model.ReceivedMessage{Source: "email", Body: "<p>Rs.10 debited.</p><p>Call us.</p>"}
	if got := displayText(msg); !strings.Contains(got, "\n") || strings.Contains(got, "<p>") {
		t.Fatalf("display text %q", got)
	}
	if got := plainBody(msg); strings.Contains(got, "\n") {
		t.Fatalf("hash text changed: %q", got)
	}
}

func TestMessageSourceReadsTheClockInTheBanksZone(t *testing.T) {
	// Extract keeps "20:41:11" from the message as 20:41:11 UTC.
	stated := time.Date(2026, 11, 10, 20, 41, 11, 0, time.UTC)
	got := messageSource(model.ReceivedMessage{Source: "sms"}, model.MessageEntities{Date: stated}, model.MessageVerdict{})
	want := time.Date(2026, 11, 10, 15, 11, 11, 0, time.UTC) // 20:41:11 IST
	if got.OccurredAt == nil || !got.OccurredAt.Equal(want) {
		t.Fatalf("occurred at %v, want %v", got.OccurredAt, want)
	}
	if got.OccurredOn == nil || got.OccurredOn.Format(time.DateOnly) != "2026-11-10" {
		t.Fatalf("occurred on %v", got.OccurredOn)
	}
}

func TestCurrency(t *testing.T) {
	for raw, want := range map[string]string{"Rs": "INR", "Rs.": "INR", "₹": "INR", "inr": "INR", " usd ": "USD", "dollars": "", "": ""} {
		if got := currency(raw); got != want {
			t.Errorf("currency(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestVerifyPassesItsScoreOn(t *testing.T) {
	b := &fakeBroker{}
	deps := WorkerDeps{Broker: b, Pipeline: fakePipeline{verifier: resultVerifier{ports.VerifyResult{Valid: true, Confidence: 0.98, Model: "jev"}}}}
	j, _ := newJob(t, model.MessageEntitiesPayload{Message: testMessage, Entities: model.MessageEntities{Amount: 10, Date: time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC)}})
	if _, err := messageVerify(deps)(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	var next model.MessageEntitiesPayload
	if err := json.Unmarshal(b.got[0].payload, &next); err != nil {
		t.Fatal(err)
	}
	if next.Entities.VerifiedConfidence == nil || *next.Entities.VerifiedConfidence != 0.98 || next.Entities.VerifiedBy != "jev" {
		t.Fatalf("entities %+v", next.Entities)
	}
}

func TestCreatePayloadCarriesTheReadableText(t *testing.T) {
	b := &fakeBroker{}
	deps := WorkerDeps{Broker: b, Pipeline: fakePipeline{memory: fakeMemory{found: true}}}
	msg := model.ReceivedMessage{Source: "email", Body: "<p>Rs.120 debited.</p><p>Call us.</p>"}
	j, _ := newJob(t, model.MessageEntitiesPayload{Message: msg, Verdict: debitVerdict, Entities: readEntities})
	if _, err := messageLookup(deps)(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	var p model.TransactionCreatePayload
	if err := json.Unmarshal(b.got[0].payload, &p); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.DisplayText, "\n") || p.Source == nil || p.Source.Kind != "EMAIL" {
		t.Fatalf("payload %+v", p)
	}
}

func TestModelNamesReachThePrediction(t *testing.T) {
	sure := 0.9
	verdict := toModelVerdict(ports.TxnVerdict{Usage: &ports.Usage{Model: "jev"}})
	prediction := toModelPrediction(ports.PredictionResult{PayeeConfidence: &sure, Reasoning: "r", Model: "haiku"}, model.MessagePredictionPredictor)
	if verdict.Model != "jev" || prediction.Model != "haiku" || prediction.Reasoning != "r" || *prediction.PayeeConfidence != 0.9 {
		t.Fatalf("verdict %+v, prediction %+v", verdict, prediction)
	}
}

func TestStatementEmailGoesToFetch(t *testing.T) {
	msg := testMessage
	verified := true
	msg.SenderVerified = &verified
	msg.Source = "email"
	msg.Provider = "gmail"
	msg.MailAccount = "someone@example.com"
	msg.Attachments = []model.MessageAttachment{
		{ID: "a", FileName: "logo.png", MimeType: "image/png"},
		{ID: "b", FileName: "statement.pdf", MimeType: "application/pdf"},
	}
	broker := &fakeBroker{}
	deps := WorkerDeps{
		Broker:   broker,
		Pipeline: fakePipeline{checker: &fakeChecker{verdict: ports.TxnVerdict{MessageType: ports.StatementMessageType}}},
	}
	j, _ := newJob(t, msg)
	if _, err := messageReceived(deps)(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	if len(broker.got) != 2 {
		t.Fatalf("enqueued %d jobs, want fetch + report: %+v", len(broker.got), broker.got)
	}
	fetch := broker.got[0]
	if fetch.jobType != model.JobTypeStatementFetch || fetch.queue != model.QueueIngest {
		t.Errorf("first job = %s on %s", fetch.jobType, fetch.queue)
	}
	var p model.StatementFetchPayload
	if err := json.Unmarshal(fetch.payload, &p); err != nil {
		t.Fatal(err)
	}
	if len(p.Attachments) != 1 || p.Attachments[0].FileName != "statement.pdf" || p.MailAccount != msg.MailAccount {
		t.Errorf("fetch payload = %+v", p)
	}
	if got := decodeReport(t, broker.got[1].payload).Outcome; got != model.MessageOutcomeStatement {
		t.Errorf("outcome = %s, want statement", got)
	}
}

func TestStatementEmailStepOff(t *testing.T) {
	msg := testMessage
	msg.Source = "email"
	msg.Provider = "gmail"
	msg.MailAccount = "someone@example.com"
	msg.Attachments = []model.MessageAttachment{{ID: "b", FileName: "statement.pdf", MimeType: "application/pdf"}}
	broker := &fakeBroker{}
	deps := WorkerDeps{
		Broker:          broker,
		Pipeline:        fakePipeline{checker: &fakeChecker{verdict: ports.TxnVerdict{MessageType: ports.StatementMessageType}}},
		StatementImport: fakeStatementPipeline{emailOff: true},
	}
	j, _ := newJob(t, msg)
	if _, err := messageReceived(deps)(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	if len(broker.got) != 1 || broker.got[0].jobType == model.JobTypeStatementFetch {
		t.Fatalf("want only the report, got %+v", broker.got)
	}
	if got := decodeReport(t, broker.got[0].payload).Outcome; got != model.MessageOutcomeStatement {
		t.Errorf("outcome = %s, want statement", got)
	}
}

func TestBillGoesToUpcomingBills(t *testing.T) {
	msg := testMessage
	msg.Source, msg.SenderVerified = "email", new(true)
	msg.Subject = "Pay Rs. 1,200 by 28 December"
	msg.Body = "Your electricity bill of Rs. 1,840.50 is due on 28-12-2026."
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
			broker := &fakeBroker{}
			deps := WorkerDeps{Broker: broker, Pipeline: fakePipeline{
				checker:   &fakeChecker{verdict: ports.TxnVerdict{MessageType: ports.BillMessageType}},
				extractor: fakeExtractor{bill: tc.bill},
			}}
			j, _ := newJob(t, msg)
			if _, err := messageReceived(deps)(context.Background(), j); err != nil {
				t.Fatal(err)
			}
			if len(broker.got) != 1 || broker.got[0].jobType != model.JobTypeMessageExtract {
				t.Fatalf("check queued %+v", broker.got)
			}
			var p model.MessageExtractPayload
			if err := json.Unmarshal(broker.got[0].payload, &p); err != nil {
				t.Fatal(err)
			}
			broker.got = nil
			j, _ = newJob(t, p)
			if _, err := messageExtract(deps)(context.Background(), j); err != nil {
				t.Fatal(err)
			}
			last := broker.got[len(broker.got)-1]
			if got := decodeReport(t, last.payload).Outcome; got != tc.outcome {
				t.Errorf("outcome = %s, want %s", got, tc.outcome)
			}
			if saved := broker.got[0].jobType == model.JobTypeBillSave; saved != (tc.outcome == model.MessageOutcomeBill) {
				t.Errorf("queued %+v", broker.got)
			}
		})
	}
	msg.SenderVerified = new(false)
	broker := &fakeBroker{}
	j, _ := newJob(t, msg)
	if _, err := messageReceived(WorkerDeps{Broker: broker, Pipeline: fakePipeline{
		checker: &fakeChecker{verdict: ports.TxnVerdict{MessageType: ports.BillMessageType}},
	}})(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	if broker.got[0].jobType != model.JobTypePipelineReport {
		t.Errorf("an unverified sender's bill was read: %+v", broker.got)
	}
}

func TestStatementNoticeWithoutPDF(t *testing.T) {
	msg := testMessage
	msg.Source = "email"
	msg.MailAccount = "someone@example.com"
	broker := &fakeBroker{}
	deps := WorkerDeps{
		Broker:   broker,
		Pipeline: fakePipeline{checker: &fakeChecker{verdict: ports.TxnVerdict{MessageType: ports.StatementMessageType}}},
	}
	j, _ := newJob(t, msg)
	if _, err := messageReceived(deps)(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	if len(broker.got) != 1 || decodeReport(t, broker.got[0].payload).Outcome != model.MessageOutcomeNotTransaction {
		t.Errorf("got %+v", broker.got)
	}
}

// The last attempt of a failing step parks the message with the error and a
// resume that runs the same step again, instead of leaving a dead job.
func TestPortFailureOnTheLastAttemptParks(t *testing.T) {
	boom := errors.New("boom")
	read := model.MessageEntities{Account: "HDFC 1234", Merchant: "Cafe", Amount: -120, Date: time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC)}
	entities := model.MessageEntitiesPayload{Message: testMessage, Entities: read}

	tests := []struct {
		name      string
		handler   func(WorkerDeps) jobrunner.HandlerFunc
		pipeline  fakePipeline
		jobType   string
		payload   any
		step      pipeline.StepID
		withDraft bool
	}{
		{"check", messageReceived, fakePipeline{checker: &fakeChecker{err: boom}},
			model.JobTypeMessageReceived, testMessage, pipeline.StepCheck, false},
		{"extract", messageExtract, fakePipeline{extractor: fakeExtractor{err: boom}},
			model.JobTypeMessageExtract, model.MessageExtractPayload{Message: testMessage}, pipeline.StepExtract, false},
		{"verify", messageVerify, fakePipeline{verifier: fakeVerifier{err: boom}},
			model.JobTypeMessageVerify, entities, pipeline.StepVerify, true},
		{"lookup", messageLookup, fakePipeline{memory: fakeMemory{err: boom}},
			model.JobTypeMessageLookup, entities, pipeline.StepLookup, true},
		{"predict", messagePredict, fakePipeline{predictor: fakePredictor{err: boom}},
			model.JobTypeMessagePredict, entities, pipeline.StepPredict, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &fakeBroker{}
			j, budget := newJob(t, tt.payload)
			j.Type, j.Attempt = tt.jobType, j.MaxAttempts

			if _, err := tt.handler(WorkerDeps{Broker: b, Pipeline: tt.pipeline})(context.Background(), j); err != nil {
				t.Fatal(err)
			}
			if len(b.got) != 1 || b.got[0].jobType != model.JobTypePipelineReport {
				t.Fatalf("queued %+v", b.got)
			}
			var report model.PipelineReportPayload
			if err := json.Unmarshal(b.got[0].payload, &report); err != nil {
				t.Fatal(err)
			}
			review := report.Review
			if report.Outcome != model.MessageOutcomeNeedsReview || review == nil ||
				review.Reason != model.ReviewReasonStepFailed || review.Step != string(tt.step) {
				t.Fatalf("report %+v", report)
			}
			if !strings.Contains(review.Error, "boom") || !strings.Contains(report.Reason, "failed 3 times") {
				t.Fatalf("error %q, reason %q", review.Error, report.Reason)
			}
			if review.Resume == nil || review.Resume.JobType != tt.jobType || review.Resume.Queue != model.QueueCipher {
				t.Fatalf("resume %+v", review.Resume)
			}
			if review.Resume.IdempotencyKey == testMessage.IdempotencyKey(budget) {
				t.Fatal("the resume must start a new run")
			}
			if (review.Draft != nil) != tt.withDraft {
				t.Fatalf("draft %+v", review.Draft)
			}
		})
	}
}

// A cancelled job (shutdown) isn't the step failing: the error goes back.
func TestCancelledLastAttemptIsNotParked(t *testing.T) {
	b := &fakeBroker{}
	j, _ := newJob(t, testMessage)
	j.Attempt = j.MaxAttempts
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := messageReceived(WorkerDeps{Broker: b, Pipeline: fakePipeline{checker: &fakeChecker{err: context.Canceled}}})(ctx, j)
	if err == nil || len(b.got) != 0 {
		t.Fatalf("err %v, queued %d", err, len(b.got))
	}
}

func TestNoCategoryParksWithTheModelsPayee(t *testing.T) {
	b := &fakeBroker{}
	read := model.MessageEntities{Account: "HDFC 1234", Merchant: "CAFE COFFEE", Amount: -120, Date: time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC)}
	j, _ := newJob(t, model.MessageEntitiesPayload{Message: testMessage, Entities: read})

	if _, err := messagePredict(WorkerDeps{Broker: b, Pipeline: fakePipeline{predictor: fakePredictor{}}})(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	var report model.PipelineReportPayload
	if err := json.Unmarshal(b.got[0].payload, &report); err != nil {
		t.Fatal(err)
	}
	review := report.Review
	if review == nil || review.Reason != model.ReviewReasonNoCategory || review.Step != string(pipeline.StepPredict) {
		t.Fatalf("report %+v", report)
	}
	if review.Suggestion == nil || review.Suggestion.PayeeName != "Cafe" || review.Resume != nil {
		t.Fatalf("review %+v", review)
	}
	if review.Draft == nil || review.Draft.Prediction.PayeeName != "Cafe" || review.Draft.Entities.Amount != -120 ||
		review.Draft.Source == nil || review.Text == "" {
		t.Fatalf("draft %+v", review.Draft)
	}
}

// K9: with verify off, a read without an amount or date is parked, not booked
// as 0 or on 0001-01-01.
func TestMissingAmountOrDateParks(t *testing.T) {
	for name, e := range map[string]model.MessageEntities{
		"no amount": {Merchant: "Cafe", Date: readEntities.Date},
		"no date":   {Merchant: "Cafe", Amount: 120},
	} {
		e := e
		b := &fakeBroker{}
		deps := WorkerDeps{Broker: b, Pipeline: fakePipeline{memory: fakeMemory{found: true}}}
		j, _ := newJob(t, model.MessageEntitiesPayload{Message: testMessage, Verdict: debitVerdict, Entities: e})
		if _, err := messageLookup(deps)(context.Background(), j); err != nil {
			t.Fatal(err)
		}
		if len(b.got) != 1 || b.got[0].jobType != model.JobTypePipelineReport ||
			decodeReport(t, b.got[0].payload).Outcome != model.MessageOutcomeNeedsReview {
			t.Fatalf("%s: queued %+v", name, b.got)
		}
	}
}

// K10: with no direction, the amount's sign would decide, and a debit read as
// positive would be booked as money in.
func TestUnknownDirectionParks(t *testing.T) {
	b := &fakeBroker{}
	deps := WorkerDeps{Broker: b, Pipeline: fakePipeline{memory: fakeMemory{found: true}}}
	j, _ := newJob(t, model.MessageEntitiesPayload{Message: testMessage, Entities: readEntities})
	if _, err := messageLookup(deps)(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	if len(b.got) != 1 || b.got[0].jobType != model.JobTypePipelineReport {
		t.Fatalf("queued %+v", b.got)
	}
}

func TestUnverifiedStatementNeverFetchesAttachments(t *testing.T) {
	no := false
	for _, verified := range []*bool{nil, &no} {
		msg := testMessage
		msg.SenderVerified = verified
		msg.MailAccount = "me@example.com"
		msg.Attachments = []model.MessageAttachment{{FileName: "statement.pdf", MimeType: "application/pdf"}}
		broker := &fakeBroker{}
		deps := WorkerDeps{Broker: broker, Pipeline: fakePipeline{checker: &fakeChecker{verdict: ports.TxnVerdict{MessageType: ports.StatementMessageType}}}}
		j, _ := newJob(t, msg)
		if _, err := messageReceived(deps)(context.Background(), j); err != nil {
			t.Fatal(err)
		}
		if len(broker.got) != 1 || broker.got[0].jobType != model.JobTypePipelineReport {
			t.Fatal("expected review only")
		}
		report := decodeReport(t, broker.got[0].payload)
		if report.Review == nil || report.Review.Reason != model.ReviewReasonUnverifiedSender || report.Review.Resume != nil {
			t.Fatal("unexpected review")
		}
	}
}

func TestLegacyEmailFormattingFlagDoesNotOverrideClassifier(t *testing.T) {
	for _, tc := range []struct {
		body        string
		transaction bool
		want        string
	}{
		{"Validate workflow run failed", false, model.JobTypePipelineReport},
		{"Rs. 3599.00 debited from credit card", true, model.JobTypeMessageExtract},
	} {
		t.Run(tc.body, func(t *testing.T) {
			j, _ := newJob(t, map[string]any{
				"source": "email", "provider": "gmail", "externalId": "m1",
				"body": tc.body, "senderVerified": true, "uncertainVisibility": true,
			})
			broker := &fakeBroker{}
			checker := &fakeChecker{verdict: ports.TxnVerdict{IsTransaction: tc.transaction}}
			deps := WorkerDeps{Broker: broker, Pipeline: fakePipeline{checker: checker}}
			if _, err := messageReceived(deps)(context.Background(), j); err != nil {
				t.Fatal(err)
			}
			if len(broker.got) != 1 || broker.got[0].jobType != tc.want {
				t.Fatalf("expected one %s job, got %v", tc.want, broker.got)
			}
			if !tc.transaction && decodeReport(t, broker.got[0].payload).Outcome != model.MessageOutcomeNotTransaction {
				t.Fatal("expected a non-transaction report")
			}
		})
	}
}

func TestEmailEvidenceBeforeBooking(t *testing.T) {
	for _, tc := range []struct {
		body   string
		amount float64
		want   string
	}{
		{"Rs. 3,599.00 debited on card XX4432", -3599, model.JobTypeTransactionCreate},
		{"INR 1,23,456.50 on card 4432", 123456.5, model.JobTypeTransactionCreate},
		{"Payment on card 4432", 4432, model.JobTypePipelineReport},
		{"Rs. 4432 on card 4432", 4432, model.JobTypeTransactionCreate},
		{"Rs. 13599.00 debited on card 4432", 3599, model.JobTypePipelineReport},
		{"Rs. 3599.50 debited on card 4432", 3599, model.JobTypePipelineReport},
		{"Rs. 3599.00 debited on card 1234", 3599, model.JobTypePipelineReport},
	} {
		b := &fakeBroker{}
		msg := testMessage
		msg.Body = tc.body
		verified := true
		msg.SenderVerified = &verified
		e := readEntities
		e.Account = "XX4432"
		e.Amount = tc.amount
		j, _ := newJob(t, model.MessageEntitiesPayload{Message: msg, Entities: e, Verdict: debitVerdict})
		deps := WorkerDeps{Broker: b, Pipeline: fakePipeline{predictor: fakePredictor{category: "Food"}}}
		if _, err := messagePredict(deps)(context.Background(), j); err != nil {
			t.Fatal(err)
		}
		if len(b.got) != 1 || b.got[0].jobType != tc.want {
			t.Fatalf("unexpected routing for %s", tc.body)
		}
		if tc.want == model.JobTypePipelineReport {
			r := decodeReport(t, b.got[0].payload)
			if r.Review == nil || r.Review.Reason != model.ReviewReasonUnverified || r.Review.Draft == nil || r.Review.Resume != nil {
				t.Fatal("expected manual review with draft")
			}
		}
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
			_, err := messageReceived(WorkerDeps{Broker: b, ParkLowConfidence: true, Pipeline: fakePipeline{checker: &fakeChecker{verdict: tt.verdict}}})(context.Background(), j)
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
		_, err := messageReceived(WorkerDeps{Broker: b, Pipeline: fakePipeline{checker: &fakeChecker{err: off}}})(context.Background(), j)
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
