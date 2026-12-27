package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// messageStates moves messages through model.InboundMessageStatus.CanMoveTo and
// queues the jobs that carry them on.
type messageStates struct {
	repo   repository.InboundMessageRepository
	jobs   budgetJobs
	broker job.Broker
}

func (s messageStates) canQueue() bool {
	return s.broker != nil
}

// forRun returns where a message stands, or nil if it has no row yet
// (its run hasn't reported). A message whose report predates its row, such as
// one reported while the table was being added, gets its row from that report.
func (s messageStates) forRun(
	ctx context.Context,
	key model.InboundMessageKey,
	chain []job.Job,
) (*model.InboundMessage, error) {
	if s.repo == nil {
		return nil, errs.New(errs.CodeInternalError, "message store is not configured")
	}
	row, err := s.repo.Get(ctx, key)
	if err == nil {
		return row, nil
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return nil, errs.Wrap(errs.CodeJobLookupFailed, "get message", err)
	}

	report := latestReport(chain)
	if report == nil {
		return nil, nil
	}
	var p model.PipelineReportPayload
	if err := json.Unmarshal(report.Payload, &p); err != nil {
		return nil, errs.Wrap(errs.CodeJobInvalidPayload, "decode report", err)
	}
	if _, err := s.repo.RecordReport(ctx, model.InboundMessageReport{
		SMSOrigin: p.Message.SMSOrigin, MailAccount: p.Message.MailAccount, Key: key, Outcome: p.Outcome, Reason: p.Reason, Review: p.Review, TransactionIDs: p.TransactionIDs,
		ReportJobID: report.ID, ReportedAt: report.CreatedAt,
	}); err != nil {
		return nil, errs.Wrap(errs.CodeJobUpdateFailed, "record message", err)
	}
	row, err = s.repo.Get(ctx, key)
	if err != nil {
		return nil, errs.Wrap(errs.CodeJobLookupFailed, "get message", err)
	}
	return row, nil
}

// latestReport is the newest pipeline.report among a message's jobs.
func latestReport(chain []job.Job) *job.Job {
	reports := slices.Clone(chain)
	return latestOf(slices.DeleteFunc(reports, func(j job.Job) bool {
		return j.Status != job.SucceededJobStatus
	}), model.JobTypePipelineReport)
}

// move makes one move of the message state machine. It fails with
// CodeJobInvalidState when the move isn't allowed, or when another request
// moved the message first (a double click).
func (s messageStates) move(ctx context.Context, row *model.InboundMessage, to model.InboundMessageStatus) error {
	if !access(ctx).message(row) {
		return errs.New(errs.CodeJobNotFound, "message not found")
	}
	if !row.Status.CanMoveTo(to) {
		return errs.New(errs.CodeJobInvalidState, "a message that is %s can't become %s", row.Status, to)
	}
	moved, err := s.repo.Transition(ctx, row.Key(), row.ReportJobID, row.Status, to)
	if err != nil {
		return errs.Wrap(errs.CodeJobUpdateFailed, "update message", err)
	}
	if !moved {
		return errs.New(errs.CodeJobInvalidState, "the message changed; reload and try again")
	}
	return nil
}

// requeue moves a message to processing and queues the job that carries it on.
// Moving first makes a double click lose here instead of queueing twice. row is
// nil for a message no run has reported on yet.
func (s messageStates) requeue(
	ctx context.Context,
	row *model.InboundMessage,
	jobType string,
	payload []byte,
	opts ...job.EnqueueOption,
) error {
	if row != nil {
		if err := s.move(ctx, row, model.InboundMessageProcessing); err != nil {
			return err
		}
	}
	return s.queue(ctx, row, jobType, payload, opts...)
}

// queue is requeue for a message already moved to processing.
func (s messageStates) queue(
	ctx context.Context,
	row *model.InboundMessage,
	jobType string,
	payload []byte,
	opts ...job.EnqueueOption,
) error {
	_, err := s.broker.Enqueue(ctx, jobType, payload, opts...)
	if err != nil {
		s.undoMove(ctx, row)
	}
	return err
}

// undoMove puts a message back after its job couldn't be queued. Best effort:
// the caller is already returning the queueing error.
func (s messageStates) undoMove(ctx context.Context, row *model.InboundMessage) {
	if row == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := s.repo.Transition(ctx, row.Key(), row.ReportJobID, model.InboundMessageProcessing, row.Status); err != nil {
		logger.Logger(ctx).Warn("couldn't put the message back", "status", row.Status, "error", err)
	}
}

// reviewed loads a message and the jobs of its run, the first being
// its message.received.
func (s messageStates) reviewed(
	ctx context.Context,
	budgetID, messageID uuid.UUID,
) (*model.InboundMessage, []job.Job, error) {
	row, err := s.byID(ctx, budgetID, messageID)
	if err != nil {
		return nil, nil, err
	}
	received, err := s.receivedJob(ctx, row)
	if err != nil {
		return nil, nil, err
	}
	chain, err := s.jobs.chain(ctx, received)
	if err != nil {
		return nil, nil, err
	}
	return row, chain, nil
}

func (s messageStates) byID(ctx context.Context, budgetID, messageID uuid.UUID) (*model.InboundMessage, error) {
	if s.repo == nil {
		return nil, errs.New(errs.CodeInternalError, "message store is not configured")
	}
	row, err := s.repo.GetByID(ctx, budgetID, messageID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errs.New(errs.CodeJobNotFound, "message not found")
	}
	if err != nil {
		return nil, errs.Wrap(errs.CodeJobLookupFailed, "get message", err)
	}
	if !access(ctx).message(row) {
		return nil, errs.New(errs.CodeJobNotFound, "message not found")
	}
	return row, nil
}

// receivedJob is the message.received job of the run that last reported on
// the message: up from its report through the jobs' parents.
func (s messageStates) receivedJob(ctx context.Context, row *model.InboundMessage) (*job.Job, error) {
	notFound := errs.New(errs.CodeJobNotFound, "the message's jobs are gone")
	report, err := s.jobs.store.GetJobByID(ctx, row.ReportJobID)
	if err != nil || report == nil || report.BudgetID == nil || *report.BudgetID != row.BudgetID {
		return nil, notFound
	}
	family, err := s.jobs.store.ListByRoot(ctx, rootID(report))
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]*job.Job, len(family))
	for i := range family {
		byID[family[i].ID] = &family[i]
	}
	for at := report; at != nil; {
		if at.Type == model.JobTypeMessageReceived {
			return at, nil
		}
		if at.ParentID == nil {
			break
		}
		at = byID[*at.ParentID]
	}
	return nil, notFound
}

func receivedMessage(j *job.Job) (msg model.ReceivedMessage, err error) {
	if err := json.Unmarshal(j.Payload, &msg); err != nil {
		return msg, errs.Wrap(errs.CodeJobInvalidPayload, "decode message", err)
	}
	return msg, nil
}
