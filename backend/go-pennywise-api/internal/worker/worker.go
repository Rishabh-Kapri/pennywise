// Package worker runs go-pennywise-api's jobs. Like internal/handler (HTTP) it
// is an inbound adapter: it turns a claimed job into a service call. These are
// the last steps of the message pipeline; the rest run in cipher.
package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/google/uuid"
)

// Deps are what the handlers call.
type Deps struct {
	Queues   []string
	Broker   job.Broker
	Messages service.MessageJobService
	// Statements saves what cipher's statement.extract read.
	Statements service.StatementService
	Bills      service.Bills
	Expected   service.ExpectedPayments
	// Receipts settles bills added on their own, once cipher has read them.
	Receipts service.ReceiptUploads
}

// Setup builds the worker on the broker main already opened, registers its
// handlers and runs it until ctx is cancelled and in-flight jobs finish. With
// no broker (JOB_DRIVER unset) nothing starts and it returns nil.
func Setup(ctx context.Context, deps Deps) error {
	if deps.Broker == nil {
		logger.Logger(ctx).Info("job worker off (JOB_DRIVER not set)")
		return nil
	}

	w, err := jobrunner.NewWorker(
		deps.Broker,
		jobrunner.WithConcurrency(3),
		jobrunner.WithQueues(deps.Queues),
		jobrunner.WithPrefix("pennywise"),
	)
	if err != nil {
		return errs.Wrap(errs.CodeWorkerCreateError, "create job worker failed", err)
	}

	w.RegisterJobHandler(model.JobTypeTransactionCreate, transactionCreate(deps))
	w.RegisterJobHandler(model.JobTypePipelineReport, pipelineReport(deps))
	w.RegisterJobHandler(model.JobTypeTransactionLearn, transactionLearn(deps))
	w.RegisterJobHandler(model.JobTypeStatementSave, statementSave(deps))
	w.RegisterJobHandler(model.JobTypeBillSave, billSave(deps))
	w.RegisterJobHandler(model.JobTypeRefundSave, refundSave(deps))
	w.RegisterJobHandler(model.JobTypeReceiptSave, receiptSave(deps))
	w.RegisterJobHandler(model.JobTypeStatementImport, statementImport(deps))

	if err := w.Run(ctx); err != nil {
		return errs.Wrap(errs.CodeWorkerRunError, "worker run failed", err)
	}
	return nil
}

// transactionCreate handles model.JobTypeTransactionCreate, the step after
// cipher has classified a message. It creates the transaction, then queues
// pipeline.report with the transaction_created outcome, or transaction_duplicate
// if the transaction was already there before this job started.
//
// Errors: CodeJobInvalidPayload (no budget, or the payload doesn't decode),
// whatever MessageJobService.CreateTransaction returns, and
// CodeJobEnqueueFailed. The runner retries them all up to MaxAttempts. That is
// safe after the transaction was created: the dedupe hash stops a second one,
// and the report keeps its idempotency key.
func transactionCreate(deps Deps) jobrunner.HandlerFunc {
	return func(ctx context.Context, j *job.Job) (json.RawMessage, error) {
		ctx, budgetID, err := jobrunner.BudgetContext(ctx, j)
		if err != nil {
			return nil, err
		}
		p, err := jobrunner.DecodePayload[model.TransactionCreatePayload](j)
		if err != nil {
			return nil, err
		}

		created, err := deps.Messages.CreateTransaction(ctx, p)
		if err != nil {
			return nil, err
		}
		if created.UnknownAccount != nil {
			return parkUnknownAccount(ctx, deps, j, budgetID, p, created)
		}
		if created.PossibleDuplicateOf != nil {
			return parkPossibleDuplicate(ctx, deps, j, budgetID, p, created)
		}
		if created.UnverifiedSender != nil {
			return parkUnverifiedSender(ctx, deps, j, budgetID, p, created)
		}
		if created.ForeignCurrency != nil {
			return parkForeignCurrency(ctx, deps, j, budgetID, p, created)
		}
		if created.UnknownCategory != nil {
			return parkUnknownCategory(ctx, deps, j, budgetID, p, created)
		}

		outcome, learn := model.MessageOutcomeTransactionCreated, created.Learn
		if created.Duplicate || (!created.Created && created.ExistingSince.Before(j.CreatedAt)) {
			created.Duplicate = true
			outcome, learn = model.MessageOutcomeTransactionDuplicate, nil
			logger.Logger(ctx).Info("message matched an existing transaction", "transactionIds", created.TransactionIDs)
		}

		_, err = jobrunner.EnqueueNext(ctx, deps.Broker, j, model.JobTypePipelineReport, model.QueuePennywise,
			p.Message.IdempotencyKey(budgetID), model.PipelineReportPayload{
				Message:        p.Message,
				Outcome:        outcome,
				TransactionIDs: created.TransactionIDs,
				Learn:          learn,
			})
		if err != nil {
			return nil, err
		}
		return jobrunner.EncodeResult(created)
	}
}

// parkPossibleDuplicate sends a message that may repeat another channel's, or
// a transaction added by hand or from a statement, to a person. Continuing
// creates it anyway.
func parkPossibleDuplicate(
	ctx context.Context,
	deps Deps,
	j *job.Job,
	budgetID uuid.UUID,
	p model.TransactionCreatePayload,
	created model.TransactionCreateResult,
) (json.RawMessage, error) {
	again := p
	again.AllowDuplicate = true
	reason := created.PossibleDuplicateReason
	if reason == "" {
		reason = "This may be the same payment as one already added from another message, but the times to be sure are missing."
	}
	return parkCreate(ctx, deps, j, budgetID, p, again, reason, model.MessageReview{
		Reason: model.ReviewReasonPossibleDuplicate, DuplicateOf: created.PossibleDuplicateOf,
	}, created)
}

// parkUnknownAccount sends a message naming no account of the budget to a
// person, who picks the account in Review. Continuing tries the same account
// again, for when one was added or given its number meanwhile.
func parkUnknownAccount(
	ctx context.Context,
	deps Deps,
	j *job.Job,
	budgetID uuid.UUID,
	p model.TransactionCreatePayload,
	created model.TransactionCreateResult,
) (json.RawMessage, error) {
	reason := "No account ends in the number this message names, so choose the account."
	if named := strings.TrimSpace(*created.UnknownAccount); named != "" {
		reason = fmt.Sprintf("No account matches %q, so choose the account.", named)
	}
	return parkCreate(ctx, deps, j, budgetID, p, p, reason, model.MessageReview{
		Reason: model.ReviewReasonUnknownAccount,
	}, created)
}

// parkUnverifiedSender sends an email whose sender couldn't be authenticated
// to a person: anyone can send mail that reads like a bank alert. Continuing
// adds it.
func parkUnverifiedSender(
	ctx context.Context,
	deps Deps,
	j *job.Job,
	budgetID uuid.UUID,
	p model.TransactionCreatePayload,
	created model.TransactionCreateResult,
) (json.RawMessage, error) {
	again := p
	again.AllowUnverifiedSender = true
	reason := fmt.Sprintf("The sender %q couldn't be confirmed, so check this came from your bank.", *created.UnverifiedSender)
	return parkCreate(ctx, deps, j, budgetID, p, again, reason, model.MessageReview{
		Reason: model.ReviewReasonUnverifiedSender,
	}, created)
}

// parkForeignCurrency sends a message whose amount is in another currency
// to a person, who enters what it cost in the budget's. Continuing adds the
// amount as it is.
func parkForeignCurrency(
	ctx context.Context,
	deps Deps,
	j *job.Job,
	budgetID uuid.UUID,
	p model.TransactionCreatePayload,
	created model.TransactionCreateResult,
) (json.RawMessage, error) {
	again := p
	again.AllowForeignCurrency = true
	reason := fmt.Sprintf("The amount is in %s, not %s, so enter what it cost.", *created.ForeignCurrency, model.BudgetCurrency)
	return parkCreate(ctx, deps, j, budgetID, p, again, reason, model.MessageReview{
		Reason: model.ReviewReasonForeignCurrency,
	}, created)
}

// parkUnknownCategory sends a message whose category can't be used (hidden,
// Ready to Assign, deleted, or a name two categories share) to a person, who
// picks one in Review. Continuing tries the same category again.
func parkUnknownCategory(
	ctx context.Context,
	deps Deps,
	j *job.Job,
	budgetID uuid.UUID,
	p model.TransactionCreatePayload,
	created model.TransactionCreateResult,
) (json.RawMessage, error) {
	reason := "The category it was given can't be used for a transaction, so choose one."
	if named := strings.TrimSpace(*created.UnknownCategory); named != "" {
		reason = fmt.Sprintf("%q can't be used for a transaction here (hidden, Ready to Assign, or two categories share the name), so choose one.", named)
	}
	return parkCreate(ctx, deps, j, budgetID, p, p, reason, model.MessageReview{
		Reason: model.ReviewReasonNoCategory,
	}, created)
}

// parkCreate parks a message at the create step. p is what was asked, which
// a person can finish in Review (the draft); again is what Continue queues,
// with its own RunID so its jobs don't share keys with this run's.
func parkCreate(
	ctx context.Context,
	deps Deps,
	j *job.Job,
	budgetID uuid.UUID,
	p, again model.TransactionCreatePayload,
	reason string,
	review model.MessageReview,
	result model.TransactionCreateResult,
) (json.RawMessage, error) {
	again.Message.RunID = "review:" + j.ID.String()
	payload, err := json.Marshal(again)
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "encode resume payload", err)
	}
	text := p.DisplayText
	if text == "" && p.Source != nil {
		text = p.Source.Text
	}
	entities := p.Entities
	draft := p
	draft.AllowDuplicate = false
	review.Step = "create"
	review.Text = text
	review.Entities = &entities
	review.Draft = &draft
	review.Resume = &model.MessageResume{
		JobType:        model.JobTypeTransactionCreate,
		Queue:          model.QueuePennywise,
		IdempotencyKey: again.Message.IdempotencyKey(budgetID),
		Payload:        payload,
	}
	_, err = jobrunner.EnqueueNext(ctx, deps.Broker, j, model.JobTypePipelineReport, model.QueuePennywise,
		p.Message.IdempotencyKey(budgetID), model.PipelineReportPayload{
			Message: p.Message,
			Outcome: model.MessageOutcomeNeedsReview,
			Reason:  reason,
			Review:  &review,
		})
	if err != nil {
		return nil, err
	}
	return jobrunner.EncodeResult(result)
}

// pipelineReport handles model.JobTypePipelineReport, the last job of every
// message whichever way it ended. It saves the outcome as the message's status
// (inbound_messages), which the Jobs screen's continue and dismiss move on
// from. After a created transaction it queues transaction.learn; otherwise
// nothing follows it.
//
// Errors: CodeJobInvalidPayload (no budget, or the payload doesn't decode),
// CodePipelineReportFailed and CodeJobEnqueueFailed. Both writes are safe to
// repeat.
func pipelineReport(deps Deps) jobrunner.HandlerFunc {
	return func(ctx context.Context, j *job.Job) (json.RawMessage, error) {
		ctx, budgetID, err := jobrunner.BudgetContext(ctx, j)
		if err != nil {
			return nil, err
		}
		p, err := jobrunner.DecodePayload[model.PipelineReportPayload](j)
		if err != nil {
			return nil, err
		}
		current, err := deps.Messages.RecordReport(ctx, j.ID, j.CreatedAt, p)
		if err != nil {
			return nil, err
		}
		if current && p.Learn != nil && !p.Message.UnverifiedEmail() {
			_, err = jobrunner.EnqueueNext(ctx, deps.Broker, j, model.JobTypeTransactionLearn, model.QueuePennywise,
				p.Message.IdempotencyKey(budgetID), *p.Learn)
		}
		return nil, err
	}
}

// transactionLearn handles model.JobTypeTransactionLearn: it runs after the
// pipeline creates a transaction, and on its own when the user corrects or
// approves one. Nothing follows it.
//
// Errors: CodeJobInvalidPayload (no budget, or the payload doesn't decode) and
// CodeTransactionLearnFailed. The runner retries them; repeating is safe.
func transactionLearn(deps Deps) jobrunner.HandlerFunc {
	return func(ctx context.Context, j *job.Job) (json.RawMessage, error) {
		ctx, _, err := jobrunner.BudgetContext(ctx, j)
		if err != nil {
			return nil, err
		}
		p, err := jobrunner.DecodePayload[model.TransactionLearnPayload](j)
		if err != nil {
			return nil, err
		}
		return nil, deps.Messages.LearnTransaction(ctx, p)
	}
}

// statementImport handles model.JobTypeStatementImport, queued by ingest for
// a PDF fetched from a statement email: it creates the import and queues its
// extract, like an upload.
func statementImport(deps Deps) jobrunner.HandlerFunc {
	return func(ctx context.Context, j *job.Job) (json.RawMessage, error) {
		ctx, _, err := jobrunner.BudgetContext(ctx, j)
		if err != nil {
			return nil, err
		}
		p, err := jobrunner.DecodePayload[model.StatementImportPayload](j)
		if err != nil {
			return nil, err
		}
		imp, err := deps.Statements.ImportFromEmail(ctx, p)
		if err != nil {
			return nil, err
		}
		return jobrunner.EncodeResult(map[string]any{"importId": imp.ID})
	}
}

// billSave handles model.JobTypeBillSave, queued by cipher for a bill it read.
// Repeating it is safe: a notice updates the bill of its period.
func billSave(deps Deps) jobrunner.HandlerFunc {
	return func(ctx context.Context, j *job.Job) (json.RawMessage, error) {
		ctx, budgetID, err := jobrunner.BudgetContext(ctx, j)
		if err != nil {
			return nil, err
		}
		p, err := jobrunner.DecodePayload[model.BillSavePayload](j)
		if err != nil {
			return nil, err
		}
		if m := p.Message; m.ExternalID != "" {
			p.Bill.SourceKey = m.Source + ":" + m.Provider + ":" + m.ExternalID
		}
		id, err := deps.Bills.SaveNotice(ctx, budgetID, p.Bill)
		if err != nil {
			return nil, err
		}
		if err := deps.Bills.SaveFiles(ctx, budgetID, id, p.Bill.SourceKey, p.Message); err != nil {
			if j.Attempt < j.MaxAttempts || ctx.Err() != nil {
				return nil, err
			}
			// The bill matters more than its PDF, which may still be in the mailbox.
			logger.Logger(ctx).Warn("couldn't keep a bill's PDF", "error", err)
		}
		return nil, nil
	}
}

// refundSave handles model.JobTypeRefundSave, queued by cipher for a refund a
// shop announced. Repeating it is safe: a message is asked about once.
func refundSave(deps Deps) jobrunner.HandlerFunc {
	return func(ctx context.Context, j *job.Job) (json.RawMessage, error) {
		ctx, budgetID, err := jobrunner.BudgetContext(ctx, j)
		if err != nil {
			return nil, err
		}
		p, err := jobrunner.DecodePayload[model.RefundSavePayload](j)
		if err != nil {
			return nil, err
		}
		m, received := p.Message, p.Message.ReceivedAt
		if received.IsZero() {
			received = j.CreatedAt
		}
		p.Refund.SourceKey = m.Source + ":" + m.Provider + ":" + m.ExternalID
		if m.ExternalID == "" {
			p.Refund.SourceKey = "job:" + j.ID.String()
		}
		p.Refund.ReceivedOn = received.Local().Format(time.DateOnly)
		return nil, deps.Expected.SaveNotice(ctx, budgetID, p.Refund)
	}
}

// statementSave handles model.JobTypeStatementSave, queued by cipher's
// statement.extract: it saves the rows onto their import, which turns it
// ready (or failed, when nothing was found). Errors: CodeJobInvalidPayload,
// and whatever StatementService.SaveExtraction returns.
func statementSave(deps Deps) jobrunner.HandlerFunc {
	return func(ctx context.Context, j *job.Job) (json.RawMessage, error) {
		ctx, _, err := jobrunner.BudgetContext(ctx, j)
		if err != nil {
			return nil, err
		}
		p, err := jobrunner.DecodePayload[model.StatementSavePayload](j)
		if err != nil {
			return nil, err
		}
		if err := deps.Statements.SaveExtraction(ctx, p); err != nil {
			return nil, err
		}
		return nil, nil
	}
}

// receiptSave handles model.JobTypeReceiptSave, queued by cipher for a bill it
// read. The service makes repeating it safe.
func receiptSave(deps Deps) jobrunner.HandlerFunc {
	return func(ctx context.Context, j *job.Job) (json.RawMessage, error) {
		ctx, _, err := jobrunner.BudgetContext(ctx, j)
		if err != nil {
			return nil, err
		}
		p, err := jobrunner.DecodePayload[model.ReceiptSavePayload](j)
		if err != nil {
			return nil, err
		}
		return nil, deps.Receipts.Save(ctx, p.UploadID)
	}
}
