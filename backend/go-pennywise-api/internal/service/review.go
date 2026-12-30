package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// MessageReview acts on messages parked for review, by their inbound_messages id.
type MessageReview struct {
	jobs     budgetJobs
	messages messageStates
	actions  *JobActions
	// accounts and categories check what a person picks.
	accounts   repository.AccountRepository
	categories repository.CategoryRepository
}

// ReviewChoice is what a person entered for a parked message.
type ReviewChoice struct {
	Currency   string    `json:"currency,omitempty"`
	PayeeName  string    `json:"payeeName"`
	CategoryID uuid.UUID `json:"categoryId"`
	AccountID  uuid.UUID `json:"accountId"`
	Amount     float64   `json:"amount"`    // positive
	Direction  string    `json:"direction"` // debit (money out) or credit (money in)
	Date       string    `json:"date"`      // YYYY-MM-DD
}

// Earlier clients prefilled foreign amounts as rupees, including in bulk.
// Check all the data that could have supplied the amount, even on messages
// parked for another reason or with a legacy Continue payload.
func requiresINR(review model.MessageReview) bool {
	if review.Reason == model.ReviewReasonForeignCurrency ||
		(review.Draft != nil && foreignCurrency(*review.Draft) != "") ||
		(review.Entities != nil && foreignCurrency(model.TransactionCreatePayload{Entities: *review.Entities}) != "") {
		return true
	}
	if review.Resume != nil {
		var p model.TransactionCreatePayload
		if json.Unmarshal(review.Resume.Payload, &p) == nil {
			return foreignCurrency(p) != "" || p.AllowForeignCurrency
		}
	}
	return false
}

// CreateFromReview finishes a parked message with a person's payee, category,
// account, amount and date, through the pipeline's create step, so the message
// stays the transaction's source. CodeInvalidArgument for a choice that doesn't
// fit the budget, CodeJobNotFound for a message it can't see,
// CodeJobInvalidState unless the message is parked with a draft.
func (s *MessageReview) CreateFromReview(ctx context.Context, messageID uuid.UUID, choice ReviewChoice) error {
	if s.jobs.store == nil || !s.messages.canQueue() || s.accounts == nil {
		return errs.New(errs.CodeJobInvalidState, "review isn't available")
	}
	day, err := checkChoice(&choice)
	if err != nil {
		return err
	}
	budgetID, err := utils.BudgetIDFromContext(ctx)
	if err != nil {
		return err
	}
	if err := s.checkAccountAndCategory(ctx, budgetID, choice); err != nil {
		return err
	}

	return s.createParked(ctx, budgetID, messageID, func(p *model.TransactionCreatePayload, review model.MessageReview) error {
		if requiresINR(review) && choice.Currency != model.BudgetCurrency {
			return errs.New(errs.CodeInvalidArgument, "open this message and enter the converted amount in INR")
		}
		p.Prediction = model.MessagePrediction{
			PayeeName: choice.PayeeName, Confidence: 1, Source: model.MessagePredictionPerson,
		}
		p.CategoryID, p.AccountID = &choice.CategoryID, &choice.AccountID
		p.Verdict.Type = choice.Direction
		p.Entities.Amount = choice.Amount
		p.Entities.Currency = model.BudgetCurrency
		p.AllowForeignCurrency = false
		p.Entities.Date = onDay(p.Entities.Date, day)
		// The person saw the warning and added it anyway.
		p.AllowDuplicate = review.Reason == model.ReviewReasonPossibleDuplicate
		return nil
	})
}

// SamePayment says a message parked as a possible duplicate is the payment it
// was matched to: it is recorded there and adds nothing.
func (s *MessageReview) SamePayment(ctx context.Context, messageID uuid.UUID) error {
	if s.jobs.store == nil || !s.messages.canQueue() {
		return errs.New(errs.CodeJobInvalidState, "review isn't available")
	}
	budgetID, err := utils.BudgetIDFromContext(ctx)
	if err != nil {
		return err
	}
	return s.createParked(ctx, budgetID, messageID, func(p *model.TransactionCreatePayload, review model.MessageReview) error {
		if review.Reason != model.ReviewReasonPossibleDuplicate || review.DuplicateOf == nil {
			return errs.New(errs.CodeJobInvalidState, "this message wasn't matched to a payment")
		}
		p.SameAs = review.DuplicateOf
		return nil
	})
}

// createParked queues transaction.create for a parked message, after change
// puts a person's answer into what was read.
func (s *MessageReview) createParked(
	ctx context.Context,
	budgetID, messageID uuid.UUID,
	change func(*model.TransactionCreatePayload, model.MessageReview) error,
) error {
	row, chain, err := s.messages.reviewed(ctx, budgetID, messageID)
	if err != nil {
		return err
	}
	if row.Status != model.InboundMessageNeedsReview || row.Review == nil || row.Review.Draft == nil {
		return errs.New(errs.CodeJobInvalidState, "this message has nothing to make a transaction from; add it by hand")
	}
	if activeJob(chain) {
		return errs.New(errs.CodeJobInvalidState, "the message is still in the pipeline")
	}
	report := jobByID(chain, row.ReportJobID)
	if report == nil {
		return errs.New(errs.CodeJobInvalidState, "the message's review isn't in this run")
	}

	p := *row.Review.Draft
	if err := change(&p, *row.Review); err != nil {
		return err
	}
	p.Message.RunID = "review:" + row.ReportJobID.String()
	payload, err := json.Marshal(p)
	if err != nil {
		return errs.Wrap(errs.CodeInternalError, "encode transaction", err)
	}

	if err := s.messages.requeue(ctx, row, model.JobTypeTransactionCreate, payload,
		job.WithQueue(model.QueuePennywise),
		job.WithBudgetID(&budgetID),
		job.WithIdempotencyKey(p.Message.IdempotencyKey(budgetID)),
		job.WithRootJobID(report.RootJobID),
		job.WithParentID(report.ParentID),
	); err != nil {
		return err
	}
	return s.jobs.store.Dismiss(ctx, []uuid.UUID{report.ID})
}

// checkChoice tidies and checks a choice, returning its day.
func checkChoice(choice *ReviewChoice) (time.Time, error) {
	choice.PayeeName = strings.TrimSpace(choice.PayeeName)
	switch {
	case choice.PayeeName == "":
		return time.Time{}, errs.New(errs.CodeInvalidArgument, "choose a payee")
	case choice.CategoryID == uuid.Nil:
		return time.Time{}, errs.New(errs.CodeInvalidArgument, "choose a category")
	case choice.AccountID == uuid.Nil:
		return time.Time{}, errs.New(errs.CodeInvalidArgument, "choose an account")
	case choice.Currency != "" && choice.Currency != model.BudgetCurrency:
		return time.Time{}, errs.New(errs.CodeInvalidArgument, "enter the amount in INR")
	case choice.Amount <= 0:
		return time.Time{}, errs.New(errs.CodeInvalidArgument, "the amount must be more than zero")
	case choice.Direction != "debit" && choice.Direction != "credit":
		return time.Time{}, errs.New(errs.CodeInvalidArgument, "say whether money went out or came in")
	}
	day, err := time.Parse(time.DateOnly, choice.Date)
	if err != nil {
		return time.Time{}, errs.New(errs.CodeInvalidArgument, "the date must be YYYY-MM-DD")
	}
	return day, nil
}

// onDay is read moved to day, keeping its clock when the day is the one read.
// Extract stores the message's clock as UTC.
func onDay(read, day time.Time) time.Time {
	if read.Year() == day.Year() && read.YearDay() == day.YearDay() {
		return read
	}
	return day
}

func (s *MessageReview) checkAccountAndCategory(ctx context.Context, budgetID uuid.UUID, choice ReviewChoice) error {
	account, err := s.accounts.GetById(ctx, budgetID, choice.AccountID)
	if err != nil || account == nil {
		return errs.New(errs.CodeInvalidArgument, "that account isn't in this budget")
	}
	if account.Closed {
		return errs.New(errs.CodeInvalidArgument, "%s is closed; reopen it or choose another account", account.Name)
	}
	categories, err := s.categories.GetAllSimplified(ctx, budgetID)
	if err != nil {
		return errs.Wrap(errs.CodeCategoryLookupFailed, "list categories", err)
	}
	if !slices.ContainsFunc(categories, func(c model.CategorySimplified) bool { return c.ID == choice.CategoryID }) {
		return errs.New(errs.CodeInvalidArgument, "that category can't be used for a transaction")
	}
	return nil
}

// ContinueMessage and DismissMessage are Continue and Dismiss by the
// message's id.
func (s *MessageReview) ContinueMessage(ctx context.Context, messageID uuid.UUID) error {
	root, err := s.messageRootID(ctx, messageID)
	if err != nil {
		return err
	}
	return s.actions.Continue(ctx, root)
}

func (s *MessageReview) DismissMessage(ctx context.Context, messageID uuid.UUID) error {
	root, err := s.messageRootID(ctx, messageID)
	if err != nil {
		return err
	}
	return s.actions.Dismiss(ctx, root)
}

func (s *MessageReview) messageRootID(ctx context.Context, messageID uuid.UUID) (uuid.UUID, error) {
	if s.jobs.store == nil {
		return uuid.Nil, errs.New(errs.CodeJobNotFound, "message not found")
	}
	budgetID, err := utils.BudgetIDFromContext(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	row, err := s.messages.byID(ctx, budgetID, messageID)
	if err != nil {
		return uuid.Nil, err
	}
	received, err := s.messages.receivedJob(ctx, row)
	if err != nil {
		return uuid.Nil, err
	}
	return received.ID, nil
}

// SourceMessage resolves a source:provider:external ID. Private or expired mail
// is indistinguishable from a missing message.
func (s *MessageReview) SourceMessage(ctx context.Context, sourceKey string) (msg model.ReceivedMessage, err error) {
	notFound := errs.New(errs.CodeJobNotFound, "message not found")
	source, rest, _ := strings.Cut(sourceKey, ":")
	provider, external, ok := strings.Cut(rest, ":")
	if !ok || s.messages.repo == nil || s.messages.jobs.store == nil {
		return msg, notFound
	}
	budgetID := utils.MustBudgetID(ctx)
	row, err := s.messages.repo.Get(ctx, model.InboundMessageKey{BudgetID: budgetID, Source: source, Provider: provider, ExternalID: external})
	if errors.Is(err, repository.ErrNotFound) {
		return msg, notFound
	}
	if err != nil {
		return msg, errs.Wrap(errs.CodeJobLookupFailed, "get message", err)
	}
	if !access(ctx).message(row) {
		return msg, notFound
	}
	received, err := s.messages.receivedJob(ctx, row)
	if err != nil {
		return msg, err
	}
	msg, err = receivedMessage(received)
	if err != nil {
		return msg, err
	}
	if msg.Key(budgetID) != row.Key() {
		return model.ReceivedMessage{}, notFound
	}
	return msg, nil
}
