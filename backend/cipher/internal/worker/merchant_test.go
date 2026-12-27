package worker

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/google/uuid"
)

type fakeMerchants struct{ remembered int }

func (m *fakeMerchants) Remember(_ context.Context, _ uuid.UUID, ids []uuid.UUID) error {
	m.remembered += len(ids)
	return nil
}

func TestPaymentRemember(t *testing.T) {
	budget := uuid.New()
	ids := []uuid.UUID{uuid.New(), uuid.New()}
	for name, c := range map[string]struct {
		payload    model.PaymentRememberPayload
		remembered int
	}{
		"now":     {model.PaymentRememberPayload{TransactionIDs: ids}, 2},
		"nothing": {model.PaymentRememberPayload{}, 0},
	} {
		body, _ := json.Marshal(c.payload)
		m := &fakeMerchants{}
		if _, err := paymentRemember(m)(context.Background(), &job.Job{BudgetID: &budget, Payload: body}); err != nil {
			t.Fatal(name, err)
		}
		if m.remembered != c.remembered {
			t.Errorf("%s: %+v", name, m)
		}
	}
}
