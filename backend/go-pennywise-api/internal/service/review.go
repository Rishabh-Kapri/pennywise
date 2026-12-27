package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

// Review acts on messages by their inbound_messages id: finishing a parked
// one with a person's own payee, category and account, and sending many
// through again from a chosen step.

// ReviewChoice is what a person entered for a parked message.
type ReviewChoice struct {
	Currency   string    `json:"currency,omitempty"` // required for a converted amount
	PayeeName  string    `json:"payeeName"`
	CategoryID uuid.UUID `json:"categoryId"`
	AccountID  uuid.UUID `json:"accountId"`
	Amount     float64   `json:"amount"`    // positive
	Direction  string    `json:"direction"` // debit (money out) or credit (money in)
	Date       string    `json:"date"`      // YYYY-MM-DD
}

// RerunInput sends messages through again from From (check, extract or
// predict). Adapter and ModelID pick what From runs, for this run only.
type RerunInput struct {
	RefetchGmail bool            `json:"refetchGmail,omitempty"`
	MessageIDs   []uuid.UUID     `json:"messageIds"`
	From         pipeline.StepID `json:"from"`
	Adapter      string          `json:"adapter,omitempty"`
	ModelID      *uuid.UUID      `json:"modelId,omitempty"`
}

// RerunResult says how many were sent and why the others weren't.
type RerunResult struct {
	Queued  int         `json:"queued"`
	Skipped []RerunSkip `json:"skipped"`
}

type RerunSkip struct {
	MessageID uuid.UUID `json:"messageId"`
	Reason    string    `json:"reason"`
}

// ReviewDeps are what the review actions check a person's choice against.
type ReviewDeps struct {
	RefetchGmail func(context.Context, string, string) (model.ReceivedMessage, error)
	Accounts     repository.AccountRepository
	Categories   repository.CategoryRepository
	LLMModels    repository.UserLLMModelRepository
}

// WithReview lets the job service finish and rerun messages from Review.
func WithReview(deps ReviewDeps) JobServiceOption {
	return func(s *jobService) { s.review = deps }
}

// maxRerun bounds one rerun request.
const maxRerun = 100

// rerunSteps are the steps a message can be sent through again from.
var rerunSteps = []pipeline.StepID{pipeline.StepCheck, pipeline.StepExtract, pipeline.StepPredict}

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

// CreateFromReview implements [JobService].
func (s *jobService) CreateFromReview(ctx context.Context, messageID uuid.UUID, choice ReviewChoice) error {
	if s.store == nil || s.broker == nil || s.review.Accounts == nil {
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

// SamePayment implements [JobService].
func (s *jobService) SamePayment(ctx context.Context, messageID uuid.UUID) error {
	if s.store == nil || s.broker == nil {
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
func (s *jobService) createParked(
	ctx context.Context,
	budgetID, messageID uuid.UUID,
	change func(*model.TransactionCreatePayload, model.MessageReview) error,
) error {
	row, chain, err := s.reviewedMessage(ctx, budgetID, messageID)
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

	// Moving first makes a double click lose here instead of queueing twice.
	if err := s.moveMessage(ctx, row, model.InboundMessageProcessing); err != nil {
		return err
	}
	if _, err := s.broker.Enqueue(ctx, model.JobTypeTransactionCreate, payload,
		job.WithQueue(model.QueuePennywise),
		job.WithBudgetID(&budgetID),
		job.WithIdempotencyKey(p.Message.IdempotencyKey(budgetID)),
		job.WithRootJobID(report.RootJobID),
		job.WithParentID(report.ParentID),
	); err != nil {
		s.undoMove(ctx, row, model.InboundMessageProcessing)
		return err
	}
	return s.store.Dismiss(ctx, []uuid.UUID{report.ID})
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

func (s *jobService) checkAccountAndCategory(ctx context.Context, budgetID uuid.UUID, choice ReviewChoice) error {
	account, err := s.review.Accounts.GetById(ctx, budgetID, choice.AccountID)
	if err != nil || account == nil {
		return errs.New(errs.CodeInvalidArgument, "that account isn't in this budget")
	}
	categories, err := s.review.Categories.GetAllSimplified(ctx, budgetID)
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
func (s *jobService) ContinueMessage(ctx context.Context, messageID uuid.UUID) error {
	root, err := s.messageRootID(ctx, messageID)
	if err != nil {
		return err
	}
	return s.Continue(ctx, root)
}

func (s *jobService) DismissMessage(ctx context.Context, messageID uuid.UUID) error {
	root, err := s.messageRootID(ctx, messageID)
	if err != nil {
		return err
	}
	return s.Dismiss(ctx, root)
}

func (s *jobService) messageRootID(ctx context.Context, messageID uuid.UUID) (uuid.UUID, error) {
	if s.store == nil {
		return uuid.Nil, errs.New(errs.CodeJobNotFound, "message not found")
	}
	budgetID, err := utils.BudgetIDFromContext(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	row, err := s.messageByID(ctx, budgetID, messageID)
	if err != nil {
		return uuid.Nil, err
	}
	received, err := s.receivedJob(ctx, row)
	if err != nil {
		return uuid.Nil, err
	}
	return received.ID, nil
}

// Rerun implements [JobService].
func (s *jobService) Rerun(ctx context.Context, in RerunInput) (RerunResult, error) {
	result := RerunResult{Skipped: []RerunSkip{}}
	if s.store == nil || s.broker == nil {
		return result, errs.New(errs.CodeJobInvalidState, "jobs aren't available")
	}
	if in.RefetchGmail {
		if err := requireOwner(ctx); err != nil {
			return result, err
		}
		if in.From != pipeline.StepCheck {
			return result, errs.New(errs.CodeInvalidArgument, "Gmail re-fetch must start at check")
		}
		if s.review.RefetchGmail == nil {
			return result, errs.New(errs.CodeMailNotConfigured, "ingest unavailable")
		}
	}
	if !slices.Contains(rerunSteps, in.From) {
		return result, errs.New(errs.CodeInvalidArgument, "a message can run again from check, extract or predict")
	}
	if len(in.MessageIDs) == 0 || len(in.MessageIDs) > maxRerun {
		return result, errs.New(errs.CodeInvalidArgument, "choose between 1 and %d messages", maxRerun)
	}
	budgetID, err := utils.BudgetIDFromContext(ctx)
	if err != nil {
		return result, err
	}
	choice, err := s.rerunChoice(ctx, budgetID, in)
	if err != nil {
		return result, err
	}

	for _, id := range in.MessageIDs {
		reason, err := s.rerunOne(ctx, budgetID, id, in.From, choice, in.RefetchGmail)
		if err != nil {
			return result, err
		}
		if reason != "" {
			result.Skipped = append(result.Skipped, RerunSkip{MessageID: id, Reason: reason})
			continue
		}
		result.Queued++
	}
	return result, nil
}

// rerunChoice checks a picked adapter or model against the step it's for:
// the adapter must be one of the step's, and the model one of the owner's
// usable models of the kind that adapter runs.
func (s *jobService) rerunChoice(ctx context.Context, budgetID uuid.UUID, in RerunInput) (*model.MessageStepChoice, error) {
	if in.Adapter == "" && in.ModelID == nil {
		return nil, nil
	}
	catalog, err := pipeline.Load()
	if err != nil {
		return nil, err
	}
	p, _ := catalog.Pipeline(pipeline.MessagePipeline)
	step, ok := p.Step(in.From)
	if !ok {
		return nil, errs.New(errs.CodeInvalidArgument, "unknown step %q", in.From)
	}
	// With only a model picked, it runs on the step's default adapter.
	adapterID := in.Adapter
	if adapterID == "" {
		adapterID = step.DefaultAdapter
	}
	adapter, ok := step.Adapter(adapterID)
	if !ok || adapter.Unavailable {
		return nil, errs.New(errs.CodeInvalidArgument, "%s can't use %q", step.Label, adapterID)
	}
	if in.ModelID != nil {
		if !adapter.UsesModel {
			return nil, errs.New(errs.CodeInvalidArgument, "%s uses no model", adapter.Label)
		}
		if s.review.LLMModels == nil {
			return nil, errs.New(errs.CodeJobInvalidState, "review isn't available")
		}
		models, err := s.review.LLMModels.ListUsableForBudget(ctx, budgetID, adapter.ModelKind)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(models, func(m model.UserLLMModel) bool { return m.ID == *in.ModelID }) {
			return nil, errs.New(errs.CodeInvalidArgument, "that model can't run %s", step.Label)
		}
	}
	return &model.MessageStepChoice{Step: string(in.From), Adapter: in.Adapter, ModelID: in.ModelID}, nil
}

// rerunOne sends one message through again from from. A reason comes back
// when this message can't be.
//
// From check it's a new run, like RunAgain: the old jobs are put away. From
// a later step it carries on like Continue, from the job that last ran that
// step (or the step before it), so what earlier steps read is kept.
func (s *jobService) rerunOne(
	ctx context.Context,
	budgetID, messageID uuid.UUID,
	from pipeline.StepID,
	choice *model.MessageStepChoice,
	refetch bool,
) (string, error) {
	row, chain, err := s.reviewedMessage(ctx, budgetID, messageID)
	if errs.HasCode(err, errs.CodeJobNotFound) {
		return "not found", nil
	}
	if err != nil {
		return "", err
	}
	stopped := row.Status == model.InboundMessageNeedsReview ||
		(row.Status == model.InboundMessageDone &&
			(row.Outcome == model.MessageOutcomeNoPrediction || row.Outcome == model.MessageOutcomeUnverified))
	if !stopped {
		return "it isn't waiting for review", nil
	}
	if activeJob(chain) {
		return "it's still in the pipeline", nil
	}
	received := chain[0]
	var msg model.ReceivedMessage
	if err := json.Unmarshal(received.Payload, &msg); err != nil {
		return "", errs.Wrap(errs.CodeJobInvalidPayload, "decode message", err)
	}
	if refetch {
		if msg.Source != model.MessageSourceEmail || msg.Provider != "gmail" || msg.MailAccount == "" || msg.ExternalID == "" || msg.Key(budgetID) != row.Key() {
			return "No original Gmail message is linked.", nil
		}
		fresh, err := s.review.RefetchGmail(ctx, msg.MailAccount, msg.ExternalID)
		if err != nil || fresh.Key(budgetID) != row.Key() || fresh.MailAccount != msg.MailAccount || strings.TrimSpace(fresh.Body) == "" {
			return "Couldn't retrieve the original email. Check the Gmail connection and message.", nil
		}
		msg = fresh
	}
	msg.RunID = "rerun:" + row.ReportJobID.String()
	msg.Choice = choice

	jobType, source, payload, err := rerunPayload(chain, from, msg)
	if err != nil {
		return "", err
	}
	if source == nil {
		return "it never reached " + string(from), nil
	}

	if err := s.moveMessage(ctx, row, model.InboundMessageProcessing); err != nil {
		if errs.HasCode(err, errs.CodeJobInvalidState) {
			return "it changed; reload and try again", nil
		}
		return "", err
	}
	opts := []job.EnqueueOption{
		job.WithQueue(model.QueueCipher),
		job.WithBudgetID(&budgetID),
		job.WithIdempotencyKey(msg.IdempotencyKey(budgetID)),
	}
	if from == pipeline.StepCheck {
		opts = append(opts, job.WithRootJobID(received.RootJobID), job.WithParentID(received.ParentID))
	} else {
		root := source.ID
		if source.RootJobID != nil {
			root = *source.RootJobID
		}
		opts = append(opts, job.WithRootJobID(&root), job.WithParentID(&source.ID))
	}
	if _, err := s.broker.Enqueue(ctx, jobType, payload, opts...); err != nil {
		s.undoMove(ctx, row, model.InboundMessageProcessing)
		return "", err
	}
	if from == pipeline.StepCheck {
		return "", s.store.Dismiss(ctx, jobIDs(chain))
	}
	if report := jobByID(chain, row.ReportJobID); report != nil {
		return "", s.store.Dismiss(ctx, []uuid.UUID{report.ID})
	}
	return "", nil
}

// rerunPayload is the job to queue for a rerun from from, and the job its
// payload comes from (nil when the message never got that far).
func rerunPayload(chain []job.Job, from pipeline.StepID, msg model.ReceivedMessage) (string, *job.Job, []byte, error) {
	switch from {
	case pipeline.StepCheck:
		payload, err := json.Marshal(msg)
		return model.JobTypeMessageReceived, &chain[0], payload, err
	case pipeline.StepExtract:
		source := latestOf(chain, model.JobTypeMessageExtract)
		if source == nil {
			return "", nil, nil, nil
		}
		var p model.MessageExtractPayload
		if err := json.Unmarshal(source.Payload, &p); err != nil {
			return "", nil, nil, errs.Wrap(errs.CodeJobInvalidPayload, "decode extract", err)
		}
		p.Message = msg
		payload, err := json.Marshal(p)
		return model.JobTypeMessageExtract, source, payload, err
	default: // predict
		source := latestOf(chain, model.JobTypeMessagePredict, model.JobTypeMessageLookup, model.JobTypeMessageVerify)
		if source == nil {
			return "", nil, nil, nil
		}
		var p model.MessageEntitiesPayload
		if err := json.Unmarshal(source.Payload, &p); err != nil {
			return "", nil, nil, errs.Wrap(errs.CodeJobInvalidPayload, "decode details", err)
		}
		p.Message = msg
		payload, err := json.Marshal(p)
		return model.JobTypeMessagePredict, source, payload, err
	}
}

// latestOf is the newest job of the first of types the chain has.
func latestOf(chain []job.Job, types ...string) *job.Job {
	for _, t := range types {
		var latest *job.Job
		for i := range chain {
			if chain[i].Type == t && (latest == nil || chain[i].CreatedAt.After(latest.CreatedAt)) {
				latest = &chain[i]
			}
		}
		if latest != nil {
			return latest
		}
	}
	return nil
}

// reviewedMessage loads a message and the jobs of its run, the first being
// its message.received.
func (s *jobService) reviewedMessage(
	ctx context.Context,
	budgetID, messageID uuid.UUID,
) (*model.InboundMessage, []job.Job, error) {
	row, err := s.messageByID(ctx, budgetID, messageID)
	if err != nil {
		return nil, nil, err
	}
	received, err := s.receivedJob(ctx, row)
	if err != nil {
		return nil, nil, err
	}
	chain, err := s.chain(ctx, received)
	if err != nil {
		return nil, nil, err
	}
	return row, chain, nil
}

func (s *jobService) messageByID(ctx context.Context, budgetID, messageID uuid.UUID) (*model.InboundMessage, error) {
	if s.messages == nil {
		return nil, errs.New(errs.CodeInternalError, "message store is not configured")
	}
	row, err := s.messages.GetByID(ctx, budgetID, messageID)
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
func (s *jobService) receivedJob(ctx context.Context, row *model.InboundMessage) (*job.Job, error) {
	notFound := errs.New(errs.CodeJobNotFound, "the message's jobs are gone")
	report, err := s.store.GetJobByID(ctx, row.ReportJobID)
	if err != nil || report == nil || report.BudgetID == nil || *report.BudgetID != row.BudgetID {
		return nil, notFound
	}
	rootID := report.ID
	if report.RootJobID != nil {
		rootID = *report.RootJobID
	}
	family, err := s.store.ListByRoot(ctx, rootID)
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
