package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/google/uuid"
)

// Nothing a message runs into ends it quietly: whatever stops it parks it in
// Review with a reason, and with what was read so far, so a person can finish
// it there.

// createPayload is the transaction.create payload for p with prediction.
func createPayload(p model.MessageEntitiesPayload, prediction model.MessagePrediction) model.TransactionCreatePayload {
	return model.TransactionCreatePayload{
		Message:     p.Message,
		Verdict:     p.Verdict,
		Entities:    p.Entities,
		Prediction:  prediction,
		Source:      messageSource(p.Message, p.Entities, p.Verdict),
		DisplayText: displayText(p.Message),
	}
}

// draftOf is the transaction p would make, for a person to finish. Without an
// amount nothing was read that a transaction could be made from.
func draftOf(p model.MessageEntitiesPayload, prediction model.MessagePrediction) *model.TransactionCreatePayload {
	if p.Entities.Amount == 0 {
		return nil
	}
	draft := createPayload(p, prediction)
	return &draft
}

// parkNoCategory parks a message predict couldn't find a category for. The
// model's payee and reasoning go with it, so only the category is left to
// choose.
func parkNoCategory(
	ctx context.Context,
	deps WorkerDeps,
	j *job.Job,
	budgetID uuid.UUID,
	p model.MessageEntitiesPayload,
	res ports.PredictionResult,
) (json.RawMessage, error) {
	suggestion := toModelPrediction(res, model.MessagePredictionPredictor)
	entities := p.Entities
	return park(ctx, deps, j, budgetID, p.Message,
		"Couldn't pick a category for this payment, so choose one.",
		model.MessageReview{
			Step:       string(pipeline.StepPredict),
			Reason:     model.ReviewReasonNoCategory,
			Entities:   &entities,
			Suggestion: &suggestion,
			Draft:      draftOf(p, suggestion),
		}, res)
}

// maxReviewError bounds the error text a review keeps.
const maxReviewError = 500

// stepFailed is the end of a step whose port failed. Before the last attempt
// it returns err for the runner to retry. On the last it parks the message
// with what went wrong, instead of leaving a dead job: Resume runs the step
// again. A cancelled job (shutdown) isn't a failure of the step.
//
// p is the step's payload, which the resume runs again with a new RunID.
// entities and draft are what was read so far, nil before extract.
func stepFailed[P any](
	ctx context.Context,
	deps WorkerDeps,
	j *job.Job,
	budgetID uuid.UUID,
	msg model.ReceivedMessage,
	step pipeline.StepID,
	err error,
	p P,
	withMessage func(P, model.ReceivedMessage) P,
	entities *model.MessageEntities,
	draft *model.TransactionCreatePayload,
) (json.RawMessage, error) {
	if wait := waitForServer(ctx, j, err); wait != nil {
		return nil, wait
	}
	if j.Attempt < j.MaxAttempts || ctx.Err() != nil {
		return nil, err
	}
	resume, rerr := resumeJob(budgetID, j, msg, j.Type, func(m model.ReceivedMessage) any {
		return withMessage(p, m)
	})
	if rerr != nil {
		return nil, err
	}
	logger.Logger(ctx).Warn("step failed on its last attempt, parking for review",
		"step", step, "attempts", j.Attempt, "error", err)
	text := err.Error()
	if len(text) > maxReviewError {
		text = text[:maxReviewError] + "…"
	}
	return park(ctx, deps, j, budgetID, msg, failureReason(step, j.Attempt, err), model.MessageReview{
		Step:     string(step),
		Reason:   model.ReviewReasonStepFailed,
		Entities: entities,
		Draft:    draft,
		Resume:   resume,
		Error:    text,
	}, map[string]string{"error": text})
}

// failureReason says in words why a step stopped.
func failureReason(step pipeline.StepID, attempts int, err error) string {
	why := "It kept failing."
	switch {
	case errs.HasCode(err, errs.CodeAIProviderNotConfigured):
		why = "No AI model is set up for it."
	case errs.HasCode(err, errs.CodeAIModelNotAllowed):
		why = "The model's privacy settings don't allow it."
	case errs.HasCode(err, errs.CodeAIModelUnreachable):
		why = "Your AI server didn't answer for two days."
	case errors.Is(err, context.DeadlineExceeded):
		why = "The model took too long to answer."
	case strings.Contains(err.Error(), "token limit"):
		why = "The model's reply was cut off."
	}
	tries := "once"
	if attempts > 1 {
		tries = fmt.Sprintf("%d times", attempts)
	}
	if errs.HasCode(err, errs.CodeAIModelUnreachable) {
		tries = "to run" // the waiting didn't count as tries
	}
	return fmt.Sprintf("The %s step failed %s. %s", step, tries, why)
}

// withReceived, withExtract and withEntities put a review's message (with its
// new RunID) back into a step's payload.
func withReceived(_ model.ReceivedMessage, m model.ReceivedMessage) model.ReceivedMessage { return m }

func withExtract(p model.MessageExtractPayload, m model.ReceivedMessage) model.MessageExtractPayload {
	p.Message = m
	return p
}

func withEntities(p model.MessageEntitiesPayload, m model.ReceivedMessage) model.MessageEntitiesPayload {
	p.Message = m
	return p
}
