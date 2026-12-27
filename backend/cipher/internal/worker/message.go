package worker

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// The message pipeline, one handler per step (the flow is drawn in
// shared/model/messagePipeline.go). Every handler has the same errors:
//
//   - CodeJobInvalidPayload: no budget, or the payload doesn't decode.
//   - CodeMessage*Failed: the step's port failed, wrapping the port's error.
//   - CodeJobEnqueueFailed: the next job couldn't be queued. Next jobs use the
//     message's idempotency key, so the retry can't queue a second one.
//
// The runner retries every error up to the job's MaxAttempts, then marks the
// job dead, so a port should only return an error for something worth
// retrying. "The answer is no" is a normal result that ends the message with a
// pipeline.report job.

// MessageDeps is what the message steps run with.
type MessageDeps struct {
	Broker job.Broker
	// Pipeline picks a step's adapter for each budget.
	Pipeline factory.MessagePipeline
	// StatementSteps says whether statements are read from email. Nil: they are.
	StatementSteps StepSwitch
	// ParkLowConfidence sends low-confidence check and verify answers to a
	// person. Off, they're only logged. Details that don't match always park.
	ParkLowConfidence bool
}

// StepSwitch says whether a budget runs a step.
type StepSwitch interface {
	Enabled(ctx context.Context, budgetID uuid.UUID, step pipeline.StepID) (bool, error)
}

// messageJob is one running job of a message step.
type messageJob struct {
	MessageDeps
	job      *job.Job
	budgetID uuid.UUID
	msg      model.ReceivedMessage
	// payloadFor is the job's payload with another message in place of its own,
	// so a parked message can run the step again under a new RunID.
	payloadFor func(model.ReceivedMessage) any
}

// messageStep is the handler of one message step. messageIn points at the
// message inside the step's payload.
func messageStep[P any](
	deps MessageDeps,
	messageIn func(*P) *model.ReceivedMessage,
	run func(messageJob, context.Context, P) (json.RawMessage, error),
) jobrunner.HandlerFunc {
	return jobrunner.ForBudget(func(ctx context.Context, j *job.Job, budgetID uuid.UUID, p P) (any, error) {
		m := messageJob{MessageDeps: deps, job: j, budgetID: budgetID, msg: *messageIn(&p)}
		m.payloadFor = func(msg model.ReceivedMessage) any {
			again := p
			*messageIn(&again) = msg
			return again
		}
		return run(m, pipeline.WithChoice(ctx, m.msg.Choice), p)
	})
}

func messageInEntities(p *model.MessageEntitiesPayload) *model.ReceivedMessage { return &p.Message }

// next queues the following step on cipher's queue.
func (m messageJob) next(ctx context.Context, jobType string, payload, output any) (json.RawMessage, error) {
	return m.enqueue(ctx, jobType, model.QueueCipher, payload, "", output)
}

// finish ends the message early by queueing its pipeline report.
func (m messageJob) finish(
	ctx context.Context, outcome model.MessageOutcome, reason string, output any,
) (json.RawMessage, error) {
	return m.enqueue(ctx, model.JobTypePipelineReport, model.QueuePennywise,
		model.PipelineReportPayload{Message: m.msg, Outcome: outcome, Reason: reason}, outcome, output)
}

func (m messageJob) enqueue(
	ctx context.Context, jobType, queue string, payload any, outcome model.MessageOutcome, output any,
) (json.RawMessage, error) {
	id, err := jobrunner.EnqueueNext(ctx, m.Broker, m.job, jobType, queue, m.msg.IdempotencyKey(m.budgetID), payload)
	if err != nil {
		return nil, err
	}
	return jobrunner.EncodeResult(
		model.MessageStepResult{Output: output, NextJobType: jobType, NextJobID: &id, Outcome: outcome},
	)
}
