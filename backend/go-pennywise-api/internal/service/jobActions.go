package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// JobActions change the budget's jobs. They return CodeJobNotFound for a job
// the budget can't see, and CodeJobInvalidState for one in the wrong state.
type JobActions struct {
	jobs         budgetJobs
	messages     messageStates
	transactions repository.TransactionRepository
	websocket    WebsocketService // nil in tests that don't look at it
}

// announce tells the budget's clients about a job a person changed. The store
// makes these changes, not the broker, which announces only its own.
func (s *JobActions) announce(ctx context.Context, j *job.Job) {
	if s.websocket == nil {
		return
	}
	budgetID := utils.MustBudgetID(ctx)
	update := job.Update{JobID: j.ID, BudgetID: &budgetID, Type: j.Type, Status: j.Status}
	if err := s.websocket.SendNotification(ctx, budgetID, model.EventJobUpdate, update); err != nil {
		logger.Logger(ctx).Warn("job update not sent", "job_id", j.ID, "err", err)
	}
}

func (s *JobActions) Retry(ctx context.Context, id uuid.UUID) error {
	if _, err := s.jobs.mutable(ctx, id); err != nil {
		return err
	}
	j, err := s.jobs.store.RetryDead(ctx, id, jobActor(ctx))
	if err != nil {
		return err
	}
	s.announce(ctx, j)
	return nil
}

func (s *JobActions) Cancel(ctx context.Context, id uuid.UUID) error {
	if _, err := s.jobs.mutable(ctx, id); err != nil {
		return err
	}
	j, err := s.jobs.store.CancelJob(ctx, id, jobActor(ctx))
	if err != nil {
		return err
	}
	s.announce(ctx, j)
	return nil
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

// RunAgain starts a finished message over from check with its stored text.
// Messages in Review and messages with live payments cannot run again.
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
	if latestReport(chain) == nil || slices.ContainsFunc(chain, func(j job.Job) bool { return j.Status != job.SucceededJobStatus }) {
		return errs.New(errs.CodeJobInvalidState, "This message hasn't finished yet.")
	}

	msg, err := receivedMessage(j)
	if err != nil {
		return err
	}
	row, err := s.messages.forRun(ctx, msg.Key(*j.BudgetID), chain)
	if err != nil {
		return err
	}
	// Check sharing before indicating whether this message has a payment.
	if row == nil || !access(ctx).message(row) {
		return errs.New(errs.CodeJobNotFound, "message not found")
	}
	if row.Status != model.InboundMessageDone || jobByID(chain, row.ReportJobID) == nil {
		return errs.New(errs.CodeJobInvalidState, "This message has a newer run, or is waiting in Review.")
	}
	if err := s.noPayment(ctx, row); err != nil {
		return err
	}

	// With the previous job's ID a double click queues just one run.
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

// noPayment refuses a message whose payment is still there. Reading it again
// could give another amount or date, and that would be a second payment.
func (s *JobActions) noPayment(ctx context.Context, row *model.InboundMessage) error {
	for _, id := range row.TransactionIDs {
		if s.transactions == nil {
			return errs.New(errs.CodeInternalError, "transaction store is not configured")
		}
		txn, err := s.transactions.GetById(ctx, row.BudgetID, id)
		if errors.Is(err, repository.ErrNotFound) {
			continue
		}
		if err != nil {
			return errs.Wrap(errs.CodeTransactionLookupFailed, "get the message's payment", err)
		}
		if txn == nil {
			return errs.New(errs.CodeTransactionLookupFailed, "could not verify the message's payment")
		}
		if !txn.Deleted {
			return errs.New(errs.CodeJobInvalidState, "This message already has a payment. Delete that payment first, then run it again.")
		}
	}
	return nil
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
