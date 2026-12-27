package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

type reviewAccounts struct {
	repository.AccountRepository
	id uuid.UUID
}

func (r reviewAccounts) GetById(_ context.Context, _, id uuid.UUID) (*model.Account, error) {
	if id != r.id {
		return nil, errors.New("no rows in result set")
	}
	return &model.Account{ID: id}, nil
}

type reviewModels struct {
	repository.UserLLMModelRepository
	models []model.UserLLMModel
}

func (r reviewModels) ListUsableForBudget(
	_ context.Context, _ uuid.UUID, kinds ...model.LLMModelKind,
) ([]model.UserLLMModel, error) {
	var out []model.UserLLMModel
	for _, m := range r.models {
		for _, k := range kinds {
			if m.Kind == k {
				out = append(out, m)
			}
		}
	}
	return out, nil
}

// parkedAtPredict is a message whose predict found no category: message,
// predict, report. Its inbound_messages row is recorded from the report.
type parkedAtPredict struct {
	budget, account, category, messageID uuid.UUID
	store                                *fakeJobStore
	messages                             *fakeMessages
	broker                               *runAgainBroker
	svc                                  JobService
	received, predict, report            job.Job
	haiku                                model.UserLLMModel
}

func newParkedAtPredict(t *testing.T) *parkedAtPredict {
	t.Helper()
	f := &parkedAtPredict{budget: uuid.New(), account: uuid.New(), category: uuid.New()}
	root, received, family := messageFamily(f.budget, model.MessageOutcomeNeedsReview)
	read := model.MessageEntities{
		Account: "HDFC 4567", Merchant: "RAMESH KUMAR", Amount: -236,
		Date: time.Date(2026, 12, 9, 19, 42, 0, 0, time.UTC),
	}
	msg := model.ReceivedMessage{Source: "email", Provider: "gmail", ExternalID: "m1"}
	entities, _ := json.Marshal(model.MessageEntitiesPayload{
		Message: msg, Verdict: model.MessageVerdict{Type: "debit"}, Entities: read,
	})
	f.predict = job.Job{
		ID: uuid.New(), Type: model.JobTypeMessagePredict, BudgetID: &f.budget, RootJobID: &root.ID,
		ParentID: &received.ID, Status: job.SucceededJobStatus, Payload: entities, CreatedAt: time.Now(),
	}
	review := &model.MessageReview{
		Step: "predict", Reason: model.ReviewReasonNoCategory, Entities: &read,
		Draft: &model.TransactionCreatePayload{
			Message: msg, Verdict: model.MessageVerdict{Type: "debit"}, Entities: read,
			Prediction: model.MessagePrediction{PayeeName: "Ramesh Kumar"},
			Source:     &model.MessageSource{Kind: "EMAIL", Text: "Sent Rs.236"},
		},
	}
	reportPayload, _ := json.Marshal(model.PipelineReportPayload{Outcome: model.MessageOutcomeNeedsReview, Review: review})
	family[2].ParentID, family[2].Payload = &f.predict.ID, reportPayload
	f.received, f.report = received, family[2]
	all := []job.Job{family[0], received, f.predict, family[2]}

	f.store = &fakeJobStore{jobs: map[uuid.UUID]*job.Job{}, family: all}
	for i := range all {
		f.store.jobs[all[i].ID] = &all[i]
	}
	f.messages = newFakeMessages()
	if _, err := f.messages.RecordReport(context.Background(), model.InboundMessageReport{
		Key: msg.Key(f.budget), Outcome: model.MessageOutcomeNeedsReview, Review: review, ReportJobID: f.report.ID,
	}); err != nil {
		t.Fatal(err)
	}
	f.messageID = f.messages.rows[msg.Key(f.budget)].ID
	f.broker = &runAgainBroker{}
	f.haiku = model.UserLLMModel{ID: uuid.New(), Kind: model.LLMModelChat, Slug: "claude-haiku"}
	f.svc = NewJobService(f.store, f.broker, fakeConnections{}, f.messages, WithReview(ReviewDeps{
		Accounts:   reviewAccounts{id: f.account},
		Categories: createCategories{id: f.category},
		LLMModels:  reviewModels{models: []model.UserLLMModel{f.haiku}},
	}))
	return f
}

func (f *parkedAtPredict) ctx() context.Context {
	return ownerAccessContext(f.budget)
}

func (f *parkedAtPredict) choice() ReviewChoice {
	return ReviewChoice{
		PayeeName: " Cab ", CategoryID: f.category, AccountID: f.account,
		Amount: 236, Direction: "debit", Date: "2026-12-09",
	}
}

func TestCreateFromReviewQueuesThePersonsTransaction(t *testing.T) {
	f := newParkedAtPredict(t)
	if err := f.svc.CreateFromReview(f.ctx(), f.messageID, f.choice()); err != nil {
		t.Fatal(err)
	}
	if f.broker.jobType != model.JobTypeTransactionCreate || f.broker.opts.Queue != model.QueuePennywise {
		t.Fatalf("queued %s on %s", f.broker.jobType, f.broker.opts.Queue)
	}
	var p model.TransactionCreatePayload
	if err := json.Unmarshal(f.broker.payload, &p); err != nil {
		t.Fatal(err)
	}
	if p.Prediction.PayeeName != "Cab" || p.Prediction.Source != model.MessagePredictionPerson ||
		*p.CategoryID != f.category || *p.AccountID != f.account || p.Verdict.Type != "debit" || p.Entities.Amount != 236 {
		t.Fatalf("payload %+v", p)
	}
	if !p.Entities.Date.Equal(time.Date(2026, 12, 9, 19, 42, 0, 0, time.UTC)) {
		t.Fatalf("the same day keeps the clock read: %v", p.Entities.Date)
	}
	if p.Source == nil || p.Source.Text != "Sent Rs.236" || p.AllowDuplicate {
		t.Fatalf("source %+v, allowDuplicate %v", p.Source, p.AllowDuplicate)
	}
	if p.Message.RunID == "" || f.broker.opts.IdempotencyKey != p.Message.IdempotencyKey(f.budget) {
		t.Fatalf("run %q, key %q", p.Message.RunID, f.broker.opts.IdempotencyKey)
	}
	if *f.broker.opts.ParentID != f.predict.ID {
		t.Fatalf("parent %v", *f.broker.opts.ParentID)
	}
	if got := f.messages.status(f.budget); got != model.InboundMessageProcessing {
		t.Fatalf("message is %s", got)
	}
	if len(f.store.dismissed) != 1 || f.store.dismissed[0] != f.report.ID {
		t.Fatalf("dismissed %v, want the report", f.store.dismissed)
	}

	// A second click finds it already moving.
	if err := f.svc.CreateFromReview(f.ctx(), f.messageID, f.choice()); !errs.HasCode(err, errs.CodeJobInvalidState) {
		t.Fatalf("second click: %v", err)
	}
}

func TestForeignReviewRequiresEnteredRupees(t *testing.T) {
	for name, change := range map[string]func(*model.MessageReview){
		"reason only": func(r *model.MessageReview) { r.Reason = model.ReviewReasonForeignCurrency },
		"review":      func(r *model.MessageReview) { r.Entities.Currency = "usd" },
		"draft":       func(r *model.MessageReview) { r.Draft.Entities.Currency = "$" },
		"source":      func(r *model.MessageReview) { r.Draft.Source.Currency = "EUR" },
		"legacy resume": func(r *model.MessageReview) {
			r.Resume.Payload = []byte(`{"allowForeignCurrency":true,"entities":{"currency":"USD"}}`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newParkedAtPredict(t)
			row, err := f.messages.GetByID(f.ctx(), f.budget, f.messageID)
			if err != nil {
				t.Fatal(err)
			}
			row.Review.Resume = &model.MessageResume{JobType: model.JobTypeTransactionCreate, Payload: []byte(`{}`)}
			change(row.Review)
			if err := f.svc.ContinueMessage(f.ctx(), f.messageID); !errs.HasCode(err, errs.CodeJobInvalidState) {
				t.Fatalf("continue: %v", err)
			}
			c := f.choice()
			for _, currency := range []string{"", "USD"} {
				c.Currency = currency
				if err := f.svc.CreateFromReview(f.ctx(), f.messageID, c); !errs.HasCode(err, errs.CodeInvalidArgument) {
					t.Fatalf("unchanged amount: %v", err)
				}
			}
			if f.messages.transitions != 0 || f.broker.jobType != "" || len(f.store.dismissed) != 0 {
				t.Fatal("an invalid choice moved the message")
			}
			c.Currency, c.Amount = "INR", 19480.50
			if err := f.svc.CreateFromReview(f.ctx(), f.messageID, c); err != nil {
				t.Fatal(err)
			}
			var p model.TransactionCreatePayload
			if err := json.Unmarshal(f.broker.payload, &p); err != nil || p.Entities.Amount != c.Amount || p.Entities.Currency != "INR" || p.Prediction.Source != model.MessagePredictionPerson {
				t.Fatalf("converted amount: %+v, err %v", p.Entities, err)
			}
		})
	}
}

func TestCreateFromReviewMovesTheDate(t *testing.T) {
	f := newParkedAtPredict(t)
	c := f.choice()
	c.Date, c.Direction = "2026-12-08", "credit"
	if err := f.svc.CreateFromReview(f.ctx(), f.messageID, c); err != nil {
		t.Fatal(err)
	}
	var p model.TransactionCreatePayload
	_ = json.Unmarshal(f.broker.payload, &p)
	if !p.Entities.Date.Equal(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)) || p.Verdict.Type != "credit" {
		t.Fatalf("date %v, type %s", p.Entities.Date, p.Verdict.Type)
	}
}

func TestCreateFromReviewRefuses(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*ReviewChoice)
		code   errs.Code
	}{
		"no payee":         {func(c *ReviewChoice) { c.PayeeName = "  " }, errs.CodeInvalidArgument},
		"no amount":        {func(c *ReviewChoice) { c.Amount = 0 }, errs.CodeInvalidArgument},
		"no direction":     {func(c *ReviewChoice) { c.Direction = "" }, errs.CodeInvalidArgument},
		"bad date":         {func(c *ReviewChoice) { c.Date = "9 Dec" }, errs.CodeInvalidArgument},
		"another account":  {func(c *ReviewChoice) { c.AccountID = uuid.New() }, errs.CodeInvalidArgument},
		"another category": {func(c *ReviewChoice) { c.CategoryID = uuid.New() }, errs.CodeInvalidArgument},
	} {
		t.Run(name, func(t *testing.T) {
			f := newParkedAtPredict(t)
			c := f.choice()
			tc.change(&c)
			if err := f.svc.CreateFromReview(f.ctx(), f.messageID, c); !errs.HasCode(err, tc.code) {
				t.Fatalf("err = %v", err)
			}
			if f.broker.jobType != "" {
				t.Fatal("nothing should be queued")
			}
		})
	}

	t.Run("another budget's message", func(t *testing.T) {
		f := newParkedAtPredict(t)
		other := utils.WithBudgetID(context.Background(), uuid.New())
		if err := f.svc.CreateFromReview(other, f.messageID, f.choice()); err == nil || f.broker.jobType != "" {
			t.Fatalf("err = %v, queued %q", err, f.broker.jobType)
		}
	})
}

func TestRerunFromPredictWithAPickedModel(t *testing.T) {
	f := newParkedAtPredict(t)
	res, err := f.svc.Rerun(f.ctx(), RerunInput{
		MessageIDs: []uuid.UUID{f.messageID}, From: pipeline.StepPredict, ModelID: &f.haiku.ID,
	})
	if err != nil || res.Queued != 1 || len(res.Skipped) != 0 {
		t.Fatalf("res %+v, err %v", res, err)
	}
	if f.broker.jobType != model.JobTypeMessagePredict || f.broker.opts.Queue != model.QueueCipher {
		t.Fatalf("queued %s on %s", f.broker.jobType, f.broker.opts.Queue)
	}
	var p model.MessageEntitiesPayload
	if err := json.Unmarshal(f.broker.payload, &p); err != nil {
		t.Fatal(err)
	}
	if p.Entities.Merchant != "RAMESH KUMAR" || p.Message.Choice == nil ||
		p.Message.Choice.Step != "predict" || *p.Message.Choice.ModelID != f.haiku.ID {
		t.Fatalf("payload %+v", p)
	}
	if *f.broker.opts.ParentID != f.predict.ID || f.broker.opts.IdempotencyKey != p.Message.IdempotencyKey(f.budget) {
		t.Fatalf("options %+v", f.broker.opts)
	}
	if len(f.store.dismissed) != 1 || f.store.dismissed[0] != f.report.ID {
		t.Fatalf("dismissed %v", f.store.dismissed)
	}

	// Already moving: skipped, not queued twice.
	res, err = f.svc.Rerun(f.ctx(), RerunInput{MessageIDs: []uuid.UUID{f.messageID}, From: pipeline.StepPredict})
	if err != nil || res.Queued != 0 || len(res.Skipped) != 1 {
		t.Fatalf("second: %+v, %v", res, err)
	}
}

func TestRerunFromCheckIsANewRun(t *testing.T) {
	f := newParkedAtPredict(t)
	res, err := f.svc.Rerun(f.ctx(), RerunInput{MessageIDs: []uuid.UUID{f.messageID}, From: pipeline.StepCheck})
	if err != nil || res.Queued != 1 {
		t.Fatalf("res %+v, err %v", res, err)
	}
	if f.broker.jobType != model.JobTypeMessageReceived || *f.broker.opts.ParentID != *f.received.ParentID {
		t.Fatalf("queued %s, options %+v", f.broker.jobType, f.broker.opts)
	}
	if len(f.store.dismissed) != 3 {
		t.Fatalf("dismissed %v, want the whole old run", f.store.dismissed)
	}
}

func TestRerunSkipsWhatItCant(t *testing.T) {
	f := newParkedAtPredict(t)
	res, err := f.svc.Rerun(f.ctx(), RerunInput{
		MessageIDs: []uuid.UUID{f.messageID, uuid.New()}, From: pipeline.StepExtract,
	})
	if err != nil || res.Queued != 0 || len(res.Skipped) != 2 {
		t.Fatalf("res %+v, err %v", res, err)
	}
	if res.Skipped[0].Reason != "it never reached extract" || res.Skipped[1].Reason != "not found" {
		t.Fatalf("skipped %+v", res.Skipped)
	}
}

func TestRerunRefusesABadPick(t *testing.T) {
	f := newParkedAtPredict(t)
	other := uuid.New()
	for name, in := range map[string]RerunInput{
		"bad step":           {MessageIDs: []uuid.UUID{f.messageID}, From: "lookup"},
		"none":               {From: pipeline.StepPredict},
		"not the owner's":    {MessageIDs: []uuid.UUID{f.messageID}, From: pipeline.StepPredict, ModelID: &other},
		"wrong kind of step": {MessageIDs: []uuid.UUID{f.messageID}, From: pipeline.StepCheck, Adapter: "regex", ModelID: &f.haiku.ID},
		"unknown adapter":    {MessageIDs: []uuid.UUID{f.messageID}, From: pipeline.StepPredict, Adapter: "magic"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := f.svc.Rerun(f.ctx(), in); !errs.HasCode(err, errs.CodeInvalidArgument) {
				t.Fatalf("err = %v", err)
			}
			if f.broker.jobType != "" {
				t.Fatal("nothing should be queued")
			}
		})
	}
}

func TestMessageActionsByID(t *testing.T) {
	f := newParkedAtPredict(t)
	if err := f.svc.DismissMessage(f.ctx(), f.messageID); err != nil {
		t.Fatal(err)
	}
	if got := f.messages.status(f.budget); got != model.InboundMessageDismissed {
		t.Fatalf("message is %s", got)
	}
	if err := f.svc.ContinueMessage(f.ctx(), uuid.New()); !errs.HasCode(err, errs.CodeJobNotFound) {
		t.Fatalf("unknown message: %v", err)
	}
}

func TestRerunRefetchGmail(t *testing.T) {
	f := newParkedAtPredict(t)
	msg := model.ReceivedMessage{Source: "email", Provider: "gmail", MailAccount: "me@example.com", ExternalID: "m1", Body: "old"}
	f.store.jobs[f.received.ID].Payload, _ = json.Marshal(msg)
	in := RerunInput{MessageIDs: []uuid.UUID{f.messageID}, From: pipeline.StepCheck, RefetchGmail: true}
	calls := 0
	f.svc.(*jobService).review.RefetchGmail = func(ctx context.Context, account, id string) (model.ReceivedMessage, error) {
		calls++
		if account != msg.MailAccount || id != msg.ExternalID {
			t.Fatal("unexpected Gmail identity")
		}
		if calls == 1 {
			return model.ReceivedMessage{}, errors.New("unavailable")
		}
		fresh := msg
		fresh.Body = "fresh"
		return fresh, nil
	}
	if _, err := f.svc.Rerun(utils.WithBudgetRole(f.ctx(), model.BudgetRoleEditor), in); err == nil || calls != 0 {
		t.Fatal("editor could fetch")
	}
	ctx := utils.WithBudgetRole(f.ctx(), model.BudgetRoleOwner)
	res, err := f.svc.Rerun(ctx, in)
	if err != nil || len(res.Skipped) != 1 || len(f.store.dismissed) != 0 || f.broker.jobType != "" || calls != 1 {
		t.Fatalf("failure: %+v %v calls %d", res, err, calls)
	}
	res, err = f.svc.Rerun(ctx, in)
	if err != nil || res.Queued != 1 || f.broker.jobType != model.JobTypeMessageReceived {
		t.Fatalf("retry: %+v %v", res, err)
	}
	var got model.ReceivedMessage
	if err := json.Unmarshal(f.broker.payload, &got); err != nil || got.Body != "fresh" || got.RunID == "" || got.Key(f.budget) != msg.Key(f.budget) {
		t.Fatalf("queued %+v %v", got, err)
	}
	res, err = f.svc.Rerun(ctx, in)
	if err != nil || res.Queued != 0 || calls != 2 {
		t.Fatalf("duplicate: %+v %v", res, err)
	}
}

// "Same payment" is offered only for a message matched to one, and records it
// there instead of making a transaction.
func TestSamePayment(t *testing.T) {
	f := newParkedAtPredict(t)
	if err := f.svc.SamePayment(f.ctx(), f.messageID); !errs.HasCode(err, errs.CodeJobInvalidState) || f.broker.jobType != "" {
		t.Fatalf("no match: err = %v, queued %q", err, f.broker.jobType)
	}

	payment := uuid.New()
	for _, row := range f.messages.rows {
		row.Review.Reason, row.Review.DuplicateOf = model.ReviewReasonPossibleDuplicate, &payment
	}
	if err := f.svc.SamePayment(f.ctx(), f.messageID); err != nil {
		t.Fatal(err)
	}
	var p model.TransactionCreatePayload
	if err := json.Unmarshal(f.broker.payload, &p); err != nil {
		t.Fatal(err)
	}
	if f.broker.jobType != model.JobTypeTransactionCreate || p.SameAs == nil || *p.SameAs != payment {
		t.Fatalf("queued %s, same as %v", f.broker.jobType, p.SameAs)
	}
	f.broker.jobType = ""
	if err := f.svc.SamePayment(f.ctx(), f.messageID); err == nil || f.broker.jobType != "" {
		t.Fatalf("second click: err = %v, queued %q", err, f.broker.jobType)
	}
}
