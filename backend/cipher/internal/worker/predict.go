package worker

import (
	"context"
	"encoding/json"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// messagePredict handles model.JobTypeMessagePredict, reached on a memory miss.
// It asks the Predictor for a payee and category.
//
// A prediction queues transaction.create on the pennywise queue. One without
// a category parks the message, with the model's payee, for a person to choose.
func messagePredict(deps MessageDeps) jobrunner.HandlerFunc {
	return messageStep(deps, messageInEntities, messageJob.predict)
}

func (m messageJob) predict(ctx context.Context, p model.MessageEntitiesPayload) (json.RawMessage, error) {
	on, err := m.Pipeline.Enabled(ctx, m.budgetID, pipeline.StepPredict)
	if err != nil {
		return nil, err
	}
	if !on {
		return m.parkNoPrediction(ctx, p, turnedOff(pipeline.StepPredict))
	}

	jobrunner.ReportProgress(ctx, job.Progress{Message: "Choosing the payee and category"})
	predictor, err := m.Pipeline.Predict(ctx, m.budgetID)
	if err != nil {
		return m.failed(ctx, pipeline.StepPredict, errs.Wrap(errs.CodeMessagePredictFailed, "pick predict adapter", err), &p)
	}
	entities := toPortEntities(p.Entities)
	entities.Direction = p.Verdict.Type
	res, err := predictor.Predict(
		llmusage.WithPurpose(ctx, model.LLMPurposePipelinePredict),
		toPortMessage(p.Message),
		entities,
	)
	if err != nil {
		return m.failed(ctx, pipeline.StepPredict, errs.Wrap(errs.CodeMessagePredictFailed, "predict", err), &p)
	}
	if res.CategoryName == "" {
		return m.parkNoCategory(ctx, p, res)
	}
	return m.createTransaction(ctx, p, res, model.MessagePredictionPredictor, res)
}

// parkNoCategory parks a message predict couldn't find a category for. The
// model's payee and reasoning go with it, so only the category is left to
// choose.
func (m messageJob) parkNoCategory(
	ctx context.Context, p model.MessageEntitiesPayload, res ports.PredictionResult,
) (json.RawMessage, error) {
	suggestion := toModelPrediction(res, model.MessagePredictionPredictor)
	return m.park(ctx, "Couldn't pick a category for this payment, so choose one.", model.MessageReview{
		Step:       string(pipeline.StepPredict),
		Reason:     model.ReviewReasonNoCategory,
		Entities:   &p.Entities,
		Suggestion: &suggestion,
		Draft:      draftOf(p, suggestion),
	}, res)
}
