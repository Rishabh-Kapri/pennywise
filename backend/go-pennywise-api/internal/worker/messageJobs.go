package worker

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// transactionCreate handles model.JobTypeTransactionCreate, the step after
// cipher has classified a message. It creates the transaction, then queues
// pipeline.report with the transaction_created outcome, or transaction_duplicate
// if the transaction was already there before this job started.
//
// Errors: CodeJobInvalidPayload (no budget, or the payload doesn't decode),
// whatever MessageTransactions.CreateTransaction returns, and
// CodeJobEnqueueFailed. The runner retries them all up to MaxAttempts. That is
// safe after the transaction was created: the dedupe hash stops a second one,
// and the report keeps its idempotency key.
func transactionCreate(deps Deps) jobrunner.HandlerFunc {
	return jobrunner.ForBudget(func(ctx context.Context, j *job.Job, budgetID uuid.UUID, p model.TransactionCreatePayload) (any, error) {
		created, err := deps.Messages.CreateTransaction(ctx, p)
		if err != nil {
			return nil, err
		}
		if created.Created && deps.Emailed.Repo != nil {
			// Its receipt may have come first.
			deps.Emailed.MatchWaiting(ctx, budgetID)
		}
		if review, reason := needsReview(created); review != nil {
			return created, park(ctx, deps, j, budgetID, p, *review, reason)
		}

		outcome, learn := model.MessageOutcomeTransactionCreated, created.Learn
		if created.Duplicate || (!created.Created && created.ExistingSince.Before(j.CreatedAt)) {
			created.Duplicate = true
			outcome, learn = model.MessageOutcomeTransactionDuplicate, nil
			logger.Logger(ctx).Info("message matched an existing transaction", "transactionIds", created.TransactionIDs)
		}

		return created, report(ctx, deps, j, budgetID, model.PipelineReportPayload{
			Message:        p.Message,
			Outcome:        outcome,
			TransactionIDs: created.TransactionIDs,
			Learn:          learn,
		})
	})
}

// needsReview says why a person has to look at a message before it becomes a
// transaction, or nil when nobody does.
func needsReview(created model.TransactionCreateResult) (*model.MessageReview, string) {
	switch {
	// Named no account of the budget. The person picks it in Review.
	case created.UnknownAccount != nil:
		reason := "No account ends in the number this message names, so choose the account."
		if named := strings.TrimSpace(*created.UnknownAccount); named != "" {
			reason = fmt.Sprintf("No account matches %q, so choose the account.", named)
		}
		return &model.MessageReview{Reason: model.ReviewReasonUnknownAccount}, reason
	// Chosen before it closed, or the payee is a transfer to it.
	case created.ClosedAccount != "":
		return &model.MessageReview{Reason: model.ReviewReasonClosedAccount}, created.ClosedAccount
	// May repeat another channel's message, or a transaction added by hand or
	// from a statement.
	case created.PossibleDuplicateOf != nil:
		return &model.MessageReview{Reason: model.ReviewReasonPossibleDuplicate, DuplicateOf: created.PossibleDuplicateOf},
			cmp.Or(created.PossibleDuplicateReason,
				"This may be the same payment as one already added from another message, but the times to be sure are missing.")
	// Anyone can send mail that reads like a bank alert.
	case created.UnverifiedSender != nil:
		return &model.MessageReview{Reason: model.ReviewReasonUnverifiedSender},
			fmt.Sprintf("The sender %q couldn't be confirmed, so check this came from your bank.", *created.UnverifiedSender)
	// The person enters what it cost in the budget's currency.
	case created.ForeignCurrency != nil:
		return &model.MessageReview{Reason: model.ReviewReasonForeignCurrency},
			fmt.Sprintf("The amount is in %s. Enter the amount charged or received in %s.", *created.ForeignCurrency, model.BudgetCurrency)
	// Hidden, Ready to Assign, deleted, or a name two categories share.
	case created.UnknownCategory != nil:
		reason := "The category it was given can't be used for a transaction, so choose one."
		if named := strings.TrimSpace(*created.UnknownCategory); named != "" {
			reason = fmt.Sprintf("%q can't be used for a transaction here (hidden, Ready to Assign, or two categories share the name), so choose one.", named)
		}
		return &model.MessageReview{Reason: model.ReviewReasonNoCategory}, reason
	}
	return nil, ""
}

// park sends a message to a person at the create step. The draft is what was
// asked, for them to finish. Continue asks again, allowing what stopped it; an
// account or category is tried again, for when it was fixed meanwhile. It has
// its own RunID so its jobs don't share keys with this run's.
func park(
	ctx context.Context,
	deps Deps,
	j *job.Job,
	budgetID uuid.UUID,
	p model.TransactionCreatePayload,
	review model.MessageReview,
	reason string,
) error {
	draft := p
	draft.AllowDuplicate = false
	review.Step, review.Draft, review.Entities, review.Text = "create", &draft, &p.Entities, p.DisplayText
	if review.Text == "" && p.Source != nil {
		review.Text = p.Source.Text
	}
	if review.Reason != model.ReviewReasonForeignCurrency {
		again := p
		again.Message.RunID = "review:" + j.ID.String()
		again.AllowDuplicate = p.AllowDuplicate || review.Reason == model.ReviewReasonPossibleDuplicate
		again.AllowUnverifiedSender = p.AllowUnverifiedSender || review.Reason == model.ReviewReasonUnverifiedSender
		payload, err := json.Marshal(again)
		if err != nil {
			return errs.Wrap(errs.CodeInternalError, "encode resume payload", err)
		}
		review.Resume = &model.MessageResume{
			JobType:        model.JobTypeTransactionCreate,
			Queue:          model.QueuePennywise,
			IdempotencyKey: again.Message.IdempotencyKey(budgetID),
			Payload:        payload,
		}
	}
	return report(ctx, deps, j, budgetID, model.PipelineReportPayload{
		Message: p.Message,
		Outcome: model.MessageOutcomeNeedsReview,
		Reason:  reason,
		Review:  &review,
	})
}

// report queues the message's pipeline.report.
func report(ctx context.Context, deps Deps, j *job.Job, budgetID uuid.UUID, p model.PipelineReportPayload) error {
	_, err := jobrunner.EnqueueNext(ctx, deps.Broker, j, model.JobTypePipelineReport, model.QueuePennywise,
		p.Message.IdempotencyKey(budgetID), p)
	return err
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
	return jobrunner.ForBudget(func(ctx context.Context, j *job.Job, budgetID uuid.UUID, p model.PipelineReportPayload) (any, error) {
		current, err := deps.Messages.RecordReport(ctx, j.ID, j.CreatedAt, p)
		if err != nil {
			return nil, err
		}
		if current && p.Learn != nil && !p.Message.UnverifiedEmail() {
			_, err = jobrunner.EnqueueNext(ctx, deps.Broker, j, model.JobTypeTransactionLearn, model.QueuePennywise,
				p.Message.IdempotencyKey(budgetID), *p.Learn)
		}
		return nil, err
	})
}

// transactionLearn handles model.JobTypeTransactionLearn: it runs after the
// pipeline creates a transaction, and on its own when the user corrects or
// approves one. Nothing follows it.
//
// Errors: CodeJobInvalidPayload (no budget, or the payload doesn't decode) and
// CodeTransactionLearnFailed. The runner retries them; repeating is safe.
func transactionLearn(deps Deps) jobrunner.HandlerFunc {
	return jobrunner.ForBudget(func(ctx context.Context, _ *job.Job, _ uuid.UUID, p model.TransactionLearnPayload) (any, error) {
		return nil, deps.Messages.LearnTransaction(ctx, p)
	})
}
