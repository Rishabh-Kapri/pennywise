package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

type learnBroker struct {
	job.Broker
	jobType string
	opts    job.EnqueueOptions
	payload []byte
}

func (b *learnBroker) Enqueue(
	_ context.Context, jobType string, payload []byte, opts ...job.EnqueueOption,
) (job.EnqueueResult, error) {
	resolved, err := job.ResolveEnqueueOptions(jobType, payload, opts...)
	if err != nil {
		return job.EnqueueResult{}, err
	}
	b.jobType, b.opts, b.payload = jobType, resolved, payload
	return job.EnqueueResult{JobID: uuid.New()}, nil
}

func TestRememberPayments(t *testing.T) {
	budget, a, b := uuid.New(), uuid.New(), uuid.New()
	ctx := utils.WithBudgetID(context.Background(), budget)
	broker := &learnBroker{}
	(&transactionService{jobBroker: broker}).rememberPayments(ctx, a, b)
	var got model.PaymentRememberPayload
	if err := json.Unmarshal(broker.payload, &got); err != nil {
		t.Fatal(err)
	}
	if broker.jobType != model.JobTypePaymentRemember || broker.opts.Queue != model.QueueCipher || *broker.opts.BudgetID != budget ||
		len(got.TransactionIDs) != 2 || got.Past {
		t.Fatalf("queued %s with %+v: %+v", broker.jobType, broker.opts, got)
	}

	broker.jobType = ""
	(&transactionService{jobBroker: broker}).rememberPayments(ctx)
	(&transactionService{}).rememberPayments(ctx, a)
	if broker.jobType != "" {
		t.Fatalf("queued %s for nothing", broker.jobType)
	}
}

func TestRefiled(t *testing.T) {
	payee, food, gifts := uuid.New(), uuid.New(), uuid.New()
	approved := func(category uuid.UUID, parts ...model.CategoryPart) *model.Transaction {
		return &model.Transaction{PayeeID: &payee, CategoryID: &category, Status: model.TransactionStatusApproved, CategoryParts: parts}
	}
	pending := approved(food)
	pending.Status = model.TransactionStatusUnapproved
	noted := approved(food)
	noted.Note, noted.Amount = "lunch", -20
	for name, c := range map[string]struct {
		before, after *model.Transaction
		want          bool
	}{
		"another category": {approved(food), approved(gifts), true},
		"approved":         {pending, approved(food), true},
		"split":            {approved(food), approved(food, model.CategoryPart{CategoryID: food}, model.CategoryPart{CategoryID: gifts}), true},
		"only a note":      {approved(food), noted, false},
	} {
		if got := refiled(c.before, c.after); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
