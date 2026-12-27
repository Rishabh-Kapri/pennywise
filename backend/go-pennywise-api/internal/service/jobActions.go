package service

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// JobActions change the budget's jobs. They return CodeJobNotFound for a job
// the budget can't see, and CodeJobInvalidState for one in the wrong state.
type JobActions struct {
	jobs     budgetJobs
	messages messageStates
}

func (s *JobActions) Retry(ctx context.Context, id uuid.UUID) error {
	if _, err := s.jobs.mutable(ctx, id); err != nil {
		return err
	}
	_, err := s.jobs.store.RetryDead(ctx, id, jobActor(ctx))
	return err
}

func (s *JobActions) Cancel(ctx context.Context, id uuid.UUID) error {
	if _, err := s.jobs.mutable(ctx, id); err != nil {
		return err
	}
	_, err := s.jobs.store.CancelJob(ctx, id, jobActor(ctx))
	return err
}

// maxRetryFailed bounds one "retry all", which runs in a single transaction.
const maxRetryFailed = 500

// RetryFailed queues every dead job with this error code again and returns how
// many it queued.
func (s *JobActions) RetryFailed(ctx context.Context, errorCode string) (int, error) {
	if s.jobs.store == nil {
		return 0, errs.New(errs.CodeJobNotFound, "job not found")
	}
	scope, err := s.jobs.scope(ctx)
	if err != nil {
		return 0, err
	}
	if requireOwner(ctx) != nil {
		scope.Accounts = nil
		scope.ExcludeMailboxBackfill = true
	}
	return s.jobs.store.RetryDeadByCode(ctx, scope, errorCode, jobActor(ctx), maxRetryFailed)
}

// RunAgain sends a message the pipeline stopped through it again, replacing
// the stopped run.
func (s *JobActions) RunAgain(ctx context.Context, id uuid.UUID) error {
	j, err := s.jobs.visible(ctx, id)
	if err != nil {
		return err
	}
	if !s.messages.canQueue() || j.BudgetID == nil || j.Type != model.JobTypeMessageReceived {
		return errs.New(errs.CodeJobInvalidState, "only a message can run again")
	}
	chain, err := s.jobs.chain(ctx, j)
	if err != nil {
		return err
	}
	if !stoppedMessage(chain) {
		return errs.New(errs.CodeJobInvalidState, "the message didn't stop in the pipeline")
	}

	msg, err := receivedMessage(j)
	if err != nil {
		return err
	}
	row, err := s.messages.forRun(ctx, msg.Key(*j.BudgetID), chain)
	if err != nil {
		return err
	}
	// A message with no row gets one when this run reports.
	if row != nil {
		if row.Status != model.InboundMessageDone || jobByID(chain, row.ReportJobID) == nil {
			return errs.New(errs.CodeJobInvalidState, "the message has a newer run")
		}
	}

	// The stopped job's ID: a double click queues one run, not two.
	msg.RunID = j.ID.String()
	payload, err := json.Marshal(msg)
	if err != nil {
		return errs.Wrap(errs.CodeInternalError, "encode message", err)
	}
	if err := s.messages.requeue(ctx, row, j.Type, payload,
		job.WithQueue(j.Queue),
		job.WithBudgetID(j.BudgetID),
		job.WithIdempotencyKey(msg.IdempotencyKey(*j.BudgetID)),
		job.WithRootJobID(j.RootJobID),
		job.WithParentID(j.ParentID),
	); err != nil {
		return err
	}
	return s.jobs.store.Dismiss(ctx, jobIDs(chain))
}

// Continue carries on with a message parked for review, from the step after
// the one that parked it. CodeJobInvalidState unless it's parked and has what a
// transaction needs.
func (s *JobActions) Continue(ctx context.Context, id uuid.UUID) error {
	j, err := s.jobs.visible(ctx, id)
	if err != nil {
		return err
	}
	if !s.messages.canQueue() || j.BudgetID == nil || j.Type != model.JobTypeMessageReceived {
		return errs.New(errs.CodeJobInvalidState, "only a message can continue")
	}
	chain, err := s.jobs.chain(ctx, j)
	if err != nil {
		return err
	}
	if activeJob(chain) {
		return errs.New(errs.CodeJobInvalidState, "the message is still in the pipeline")
	}
	msg, err := receivedMessage(j)
	if err != nil {
		return err
	}
	row, err := s.messages.forRun(ctx, msg.Key(*j.BudgetID), chain)
	if err != nil {
		return err
	}
	if row != nil && row.Status == model.InboundMessageNeedsReview && row.Review != nil && requiresINR(*row.Review) {
		return errs.New(errs.CodeJobInvalidState, "open this message and enter the converted amount in INR")
	}
	if row == nil || row.Status != model.InboundMessageNeedsReview || row.Review == nil || row.Review.Resume == nil {
		return errs.New(errs.CodeJobInvalidState, "the message isn't waiting for review")
	}
	report := jobByID(chain, row.ReportJobID)
	if report == nil {
		return errs.New(errs.CodeJobInvalidState, "the message's review isn't in this run")
	}

	resume := row.Review.Resume
	if err := s.messages.requeue(ctx, row, resume.JobType, resume.Payload,
		job.WithQueue(resume.Queue),
		job.WithBudgetID(j.BudgetID),
		job.WithIdempotencyKey(resume.IdempotencyKey),
		job.WithRootJobID(report.RootJobID),
		job.WithParentID(report.ParentID),
	); err != nil {
		return err
	}
	// The run goes on from the step that parked, so its report is over.
	return s.jobs.store.Dismiss(ctx, []uuid.UUID{report.ID})
}

// Dismiss hides a finished job and what followed it. CodeJobInvalidState while
// any of them is still running, or for a job that fanned out into several
// messages.
func (s *JobActions) Dismiss(ctx context.Context, id uuid.UUID) error {
	j, err := s.jobs.mutable(ctx, id)
	if err != nil {
		return err
	}
	chain, err := s.jobs.chain(ctx, j)
	if err != nil {
		return err
	}
	for i := range chain {
		fannedOut := chain[i].ID != j.ID && chain[i].Type == model.JobTypeMessageReceived
		if fannedOut || activeJob(chain[i:i+1]) {
			return errs.New(errs.CodeJobInvalidState, "this job can't be dismissed")
		}
	}
	// The message first: if hiding the jobs then fails, dismissing again
	// finishes the job and finds the message already dismissed.
	if j.Type == model.JobTypeMessageReceived && j.BudgetID != nil {
		msg, err := receivedMessage(j)
		if err != nil {
			return err
		}
		row, err := s.messages.forRun(ctx, msg.Key(*j.BudgetID), chain)
		if err != nil {
			return err
		}
		if row != nil && row.Status != model.InboundMessageDismissed {
			if row.Status == model.InboundMessageProcessing || jobByID(chain, row.ReportJobID) == nil {
				return errs.New(errs.CodeJobInvalidState, "the message has a newer run")
			}
			if err := s.messages.move(ctx, row, model.InboundMessageDismissed); err != nil {
				return err
			}
		}
	}
	return s.jobs.store.Dismiss(ctx, jobIDs(chain))
}

// stoppedMessage reports whether a message's jobs all finished and the pipeline
// ended it without the transaction it should have had.
func stoppedMessage(chain []job.Job) bool {
	stopped := false
	for i := range chain {
		if chain[i].Status != job.SucceededJobStatus {
			return false
		}
		if chain[i].Type != model.JobTypePipelineReport {
			continue
		}
		var report model.PipelineReportPayload
		if err := json.Unmarshal(chain[i].Payload, &report); err != nil {
			return false
		}
		stopped = report.Outcome == model.MessageOutcomeUnverified || report.Outcome == model.MessageOutcomeNoPrediction
	}
	return stopped
}
