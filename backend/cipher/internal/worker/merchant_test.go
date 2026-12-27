package worker

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/memory"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/google/uuid"
)

type fakeMerchants struct{ remembered, caughtUp int }

func (m *fakeMerchants) Remember(_ context.Context, _ uuid.UUID, ids []uuid.UUID) error {
	m.remembered += len(ids)
	return nil
}

func (m *fakeMerchants) Backfill(_ context.Context, _ uuid.UUID, ids []uuid.UUID, dry bool) (memory.Catchup, error) {
	if !dry {
		m.caughtUp += len(ids)
	}
	return memory.Catchup{}, nil
}

func TestPaymentRememberNeverTakesNothingForEverything(t *testing.T) {
	budget := uuid.New()
	ids := []uuid.UUID{uuid.New(), uuid.New()}
	for name, c := range map[string]struct {
		payload              model.PaymentRememberPayload
		remembered, caughtUp int
	}{
		"now":     {model.PaymentRememberPayload{TransactionIDs: ids}, 2, 0},
		"past":    {model.PaymentRememberPayload{TransactionIDs: ids, Past: true}, 0, 2},
		"nothing": {model.PaymentRememberPayload{Past: true}, 0, 0},
	} {
		body, _ := json.Marshal(c.payload)
		m := &fakeMerchants{}
		if _, err := paymentRemember(m)(context.Background(), &job.Job{BudgetID: &budget, Payload: body}); err != nil {
			t.Fatal(name, err)
		}
		if m.remembered != c.remembered || m.caughtUp != c.caughtUp {
			t.Errorf("%s: %+v", name, m)
		}
	}
}
