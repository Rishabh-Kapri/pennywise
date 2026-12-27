package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
)

// Nothing a message runs into ends it quietly: whatever stops it parks it in
// Review with a reason, and with what was read so far, so a person can finish
// it there.

// maxReviewError bounds the error text a review keeps.
const maxReviewError = 500

// failed is the end of a step whose port failed. Before the last attempt
// it returns err for the runner to retry. On the last it parks the message
// with what went wrong, instead of leaving a dead job: Resume runs the step
// again. A cancelled job (shutdown) isn't a failure of the step.
//
// read is what was read so far, nil before extract.
func (m messageJob) failed(
	ctx context.Context, step pipeline.StepID, err error, read *model.MessageEntitiesPayload,
) (json.RawMessage, error) {
	if wait := waitForServer(ctx, m.job, err); wait != nil {
		return nil, wait
	}
	attempts := m.job.Attempt
	if attempts < m.job.MaxAttempts || ctx.Err() != nil {
		return nil, err
	}
	resume, rerr := m.resumeJob(m.job.Type, m.payloadFor)
	if rerr != nil {
		return nil, err
	}
	logger.Logger(ctx).Warn("step failed on its last attempt, parking for review",
		"step", step, "attempts", attempts, "status", errs.StatusOf(err))
	text := err.Error()
	if len(text) > maxReviewError {
		text = text[:maxReviewError] + "…"
	}
	review := model.MessageReview{
		Step:   string(step),
		Reason: model.ReviewReasonStepFailed,
		Resume: resume,
		Error:  text,
	}
	if read != nil {
		review.Entities = &read.Entities
		review.Draft = draftOf(*read, model.MessagePrediction{})
	}
	return m.park(ctx, failureReason(step, attempts, err), review, map[string]string{"error": text})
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

// reviewThreshold is the confidence below which a step's answer goes to a person.
const reviewThreshold = 0.7

// shouldPark reports whether a step's confidence is low enough to park the
// message. Until ParkLowConfidence is on it only logs what it would have parked,
// so the threshold can be checked against real scores first. No score means
// the adapter doesn't give one.
func (d MessageDeps) shouldPark(ctx context.Context, step pipeline.StepID, confidence *float64) bool {
	if confidence == nil || *confidence >= reviewThreshold {
		return false
	}
	if !d.ParkLowConfidence {
		logger.Logger(ctx).Info("low confidence, would park for review", "step", step, "confidence", *confidence)
		return false
	}
	return true
}

// park ends the message's run until a person decides what to do with it.
func (m messageJob) park(
	ctx context.Context, reason string, review model.MessageReview, output any,
) (json.RawMessage, error) {
	review.Text = displayText(m.msg)
	return m.enqueue(ctx, model.JobTypePipelineReport, model.QueuePennywise, model.PipelineReportPayload{
		Message: m.msg, Outcome: model.MessageOutcomeNeedsReview, Reason: reason, Review: &review,
	}, model.MessageOutcomeNeedsReview, output)
}

// resumeJob is the job that carries on after a person says continue. The
// parked job's ID makes its run new, so a double click can't queue it twice.
func (m messageJob) resumeJob(
	jobType string, payload func(model.ReceivedMessage) any,
) (*model.MessageResume, error) {
	msg := m.msg
	msg.RunID = "review:" + m.job.ID.String()
	raw, err := json.Marshal(payload(msg))
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "encode resume payload", err)
	}
	return &model.MessageResume{
		JobType:        jobType,
		Queue:          model.QueueCipher,
		IdempotencyKey: msg.IdempotencyKey(m.budgetID),
		Payload:        raw,
	}, nil
}
