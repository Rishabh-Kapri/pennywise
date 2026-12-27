package worker

import (
	"context"
	"encoding/json"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
)

// messageLookup handles model.JobTypeMessageLookup. It looks for the payee and
// category in what the budget already knows (payee rules, then similar past
// transactions), which skips the LLM when the merchant has been seen before.
//
// A hit queues transaction.create on the pennywise queue. A miss queues
// message.predict.
func messageLookup(deps MessageDeps) jobrunner.HandlerFunc {
	return messageStep(deps, messageInEntities, messageJob.lookup)
}

// lookupOutput is what the lookup step stores as its result.
type lookupOutput struct {
	Found bool                    `json:"found"`
	Match *ports.PredictionResult `json:"match,omitempty"`
}

func (m messageJob) lookup(ctx context.Context, p model.MessageEntitiesPayload) (json.RawMessage, error) {
	on, err := m.Pipeline.Enabled(ctx, m.budgetID, pipeline.StepLookup)
	if err != nil {
		return nil, err
	}
	if !on {
		return m.sendEntities(ctx, p, turnedOff(pipeline.StepLookup), pipeline.StepPredict)
	}

	memory, err := m.Pipeline.Lookup(ctx, m.budgetID)
	if err != nil {
		return m.failed(ctx, pipeline.StepLookup, errs.Wrap(errs.CodeMessageLookupFailed, "pick lookup adapter", err), &p)
	}
	res, found, err := memory.Lookup(ctx, toPortMessage(p.Message), toPortEntities(p.Entities))
	if err != nil {
		return m.failed(ctx, pipeline.StepLookup, errs.Wrap(errs.CodeMessageLookupFailed, "memory lookup", err), &p)
	}
	if !found {
		return m.sendEntities(ctx, p, lookupOutput{}, pipeline.StepPredict)
	}
	return m.createTransaction(ctx, p, res, model.MessagePredictionMemory, lookupOutput{Found: true, Match: &res})
}
