package service

import (
	"context"
	"encoding/json"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

// ReceiptMemory has cipher bring what it remembers of a payment's receipt up to
// date. Call it once a change is saved. A failure is only logged: the change
// stands either way. The zero value does nothing.
type ReceiptMemory struct {
	Reads  repository.ReceiptReadRepository
	Broker job.Broker
}

// Changed is for payments that changed or were deleted. Most have no receipt.
func (m ReceiptMemory) Changed(ctx context.Context, ids ...uuid.UUID) {
	if m.Reads == nil || m.Broker == nil {
		return
	}
	for _, id := range ids {
		read, err := m.Reads.Get(ctx, utils.MustBudgetID(ctx), id)
		if err != nil {
			logger.Logger(ctx).Warn("couldn't check a payment for a receipt", "transactionId", id, "error", err)
			continue
		}
		if read != nil {
			m.queue(ctx, id)
		}
	}
}

// Unread is for a payment whose document was deleted, and any reading with it.
func (m ReceiptMemory) Unread(ctx context.Context, id uuid.UUID) {
	if m.Broker != nil {
		m.queue(ctx, id)
	}
}

func (m ReceiptMemory) queue(ctx context.Context, id uuid.UUID) {
	budgetID := utils.MustBudgetID(ctx)
	body, err := json.Marshal(model.ReceiptRememberPayload{TransactionID: id})
	if err == nil {
		_, err = m.Broker.Enqueue(ctx, model.JobTypeReceiptRemember, body, job.WithQueue(model.QueueCipher), job.WithBudgetID(&budgetID))
	}
	if err != nil {
		logger.Logger(ctx).Warn("couldn't queue remembering a receipt", "transactionId", id, "error", err)
	}
}
