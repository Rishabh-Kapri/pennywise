package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

const (
	defaultJobTreeLimit = 30
	maxJobTreeLimit     = 1000
	jobDoneWindow       = 24 * time.Hour
)

// JobListInput is the Jobs screen's filter. Status also accepts "retrying".
type JobListInput struct {
	Status    string
	Type      string
	Queue     string
	ErrorCode string
	JobID     *uuid.UUID
	Since     *time.Time
	Limit     int
	Offset    int
}

// JobSummary is one job in a tree, without its payload. Label is a short
// description for the list: the message's subject or the mailbox address.
type JobSummary struct {
	ID          uuid.UUID     `json:"id"`
	ParentID    *uuid.UUID    `json:"parentId,omitempty"`
	Type        string        `json:"type"`
	Queue       string        `json:"queue"`
	Status      job.JobStatus `json:"status"`
	Attempt     int           `json:"attempt"`
	MaxAttempts int           `json:"maxAttempts"`
	Label       string        `json:"label,omitempty"`
	Source      string        `json:"source,omitempty"` // message.received only: email, sms or api
	// StatementRows is how many rows a finished statement.extract read; 0
	// means it found no transactions. Nil for other jobs.
	StatementRows *int `json:"statementRows,omitempty"`
	// TransactionIDs are what a finished transaction.create made (or found
	// already there), so the client can open them. Nil for other jobs.
	TransactionIDs []uuid.UUID `json:"transactionIds,omitempty"`
	// Receipt is what became of the bill or receipt a receipt.* job is about.
	Receipt *JobReceipt `json:"receipt,omitempty"`
	// Private: the job is about something the caller can't open, so its
	// error, history and data are left out.
	Private bool `json:"private,omitempty"`
	// AgentRunID and Usage are set for a step that called models: its agent
	// run, and what its calls used (tokens, cost) so far.
	AgentRunID  *uuid.UUID      `json:"agentRunId,omitempty"`
	Usage       *job.ModelUsage `json:"usage,omitempty"`
	Progress    json.RawMessage `json:"progress,omitempty"`
	LastError   string          `json:"lastError,omitempty"`
	RunAt       time.Time       `json:"runAt"`
	StartedAt   *time.Time      `json:"startedAt,omitempty"`
	CompletedAt *time.Time      `json:"completedAt,omitempty"`
	CreatedAt   time.Time       `json:"createdAt"`
}

// JobTreeView is a top-level job and everything under it, oldest first.
type JobTreeView struct {
	RootID uuid.UUID    `json:"rootId"`
	Jobs   []JobSummary `json:"jobs"`
}

type JobCountsView struct {
	Running  int `json:"running"`
	Queued   int `json:"queued"`
	Retrying int `json:"retrying"`
	Failed   int `json:"failed"`
	Done     int `json:"done"` // in the last 24 hours
}

type JobFailureView struct {
	Code     string    `json:"code"`
	Message  string    `json:"message"`
	Count    int       `json:"count"`
	LastSeen time.Time `json:"lastSeen"`
}

// JobList is the Jobs screen. Enabled is false when this service has no job
// store (JOB_DRIVER is unset or memory).
type JobList struct {
	Enabled  bool             `json:"enabled"`
	Counts   JobCountsView    `json:"counts"`
	Failures []JobFailureView `json:"failures"`
	Trees    []JobTreeView    `json:"trees"`
	Total    int              `json:"total"`
}

type JobEventView struct {
	Type       job.JobEventType `json:"type"`
	Status     job.JobStatus    `json:"status"`
	Attempt    int              `json:"attempt"`
	Actor      string           `json:"actor"`
	Error      string           `json:"error,omitempty"`
	Reason     string           `json:"reason,omitempty"`
	DurationMs *int64           `json:"durationMs,omitempty"`
	NextRunAt  *time.Time       `json:"nextRunAt,omitempty"`
	CreatedAt  time.Time        `json:"createdAt"`
}

// JobDetail is one job in full, for the details panel.
type JobDetail struct {
	JobSummary
	CorrelationID string          `json:"correlationId,omitempty"`
	OriginService string          `json:"originService,omitempty"`
	LockedBy      string          `json:"lockedBy,omitempty"`
	Payload       json.RawMessage `json:"payload,omitempty"`
	Result        json.RawMessage `json:"result,omitempty"`
	Events        []JobEventView  `json:"events"`
}

// JobService shows the budget's jobs. The budget comes from ctx.
type JobService interface {
	List(ctx context.Context, input JobListInput) (JobList, error)
	// Get, Retry and Cancel return CodeJobNotFound for a job the budget can't
	// see. Retry and Cancel return CodeJobInvalidState when the job isn't dead
	// or queued, respectively.
	Get(ctx context.Context, id uuid.UUID) (JobDetail, error)
	Retry(ctx context.Context, id uuid.UUID) error
	Cancel(ctx context.Context, id uuid.UUID) error
	// RetryFailed queues every dead job with this error code again and returns
	// how many it queued.
	RetryFailed(ctx context.Context, errorCode string) (int, error)
	// RunAgain sends a finished message through the pipeline again from the
	// start, whatever it came to, replacing the old run. CodeJobInvalidState
	// while it is still running, waits in Review, or its payment exists.
	RunAgain(ctx context.Context, id uuid.UUID) error
	// Continue carries on with a message parked for review, from the step after
	// the one that parked it. CodeJobInvalidState unless it's parked and has
	// what a transaction needs.
	Continue(ctx context.Context, id uuid.UUID) error
	// Dismiss hides a finished job and what followed it. CodeJobInvalidState
	// while any of them is still running, or for a job that fanned out into
	// several messages.
	Dismiss(ctx context.Context, id uuid.UUID) error

	// SourceMessage is the message with this source key, as source:provider:
	// external id. CodeJobNotFound when it's gone or the caller may not read it.
	SourceMessage(ctx context.Context, sourceKey string) (model.ReceivedMessage, error)

	// CreateFromReview finishes a parked message with a person's payee,
	// category, account, amount and date, through the pipeline's create step,
	// so the message stays the transaction's source. CodeInvalidArgument for
	// a choice that doesn't fit the budget, CodeJobNotFound for a message it
	// can't see, CodeJobInvalidState unless the message is parked with a draft.
	CreateFromReview(ctx context.Context, messageID uuid.UUID, choice ReviewChoice) error
	// SamePayment says a message parked as a possible duplicate is the payment
	// it was matched to: it is recorded there and adds nothing.
	SamePayment(ctx context.Context, messageID uuid.UUID) error
	// ContinueMessage and DismissMessage are Continue and Dismiss by the
	// message's inbound_messages id.
	ContinueMessage(ctx context.Context, messageID uuid.UUID) error
	DismissMessage(ctx context.Context, messageID uuid.UUID) error
	// Rerun sends stopped messages through again from a step, optionally with
	// an adapter or model picked for that step and run. Messages that can't
	// be are skipped with a reason. CodeInvalidArgument for a bad step or pick.
	Rerun(ctx context.Context, in RerunInput) (RerunResult, error)
}

type jobService struct {
	store       job.JobStore // nil when JOB_DRIVER is unset or memory
	broker      job.Broker
	connections repository.MailConnectionRepository
	// messages is where each message stands. Continue, RunAgain and Dismiss
	// move it through model.InboundMessageStatus.CanMoveTo.
	messages repository.InboundMessageRepository
	// statements names statement jobs queued before their payload carried
	// the file name. Optional.
	statements repository.StatementImportRepository
	// review checks what a person picks in Review. Optional; without it
	// CreateFromReview refuses.
	review ReviewDeps
	// uploads and reads say what became of receipts, and whose they are. Optional.
	uploads repository.ReceiptUploadRepository
	reads   repository.ReceiptReadRepository
}

type JobServiceOption func(*jobService)

// WithStatementImports lets the job list name older statement jobs by their
// import's file name.
func WithStatementImports(repo repository.StatementImportRepository) JobServiceOption {
	return func(s *jobService) { s.statements = repo }
}

// hiddenRootJobTypes are jobs that only add noise as their own entry in the
// list. Inside a message's pipeline they're still shown.
var hiddenRootJobTypes = []string{model.JobTypeTransactionLearn, model.JobTypeReceiptRemember, model.JobTypePaymentRemember}

func NewJobService(
	store job.JobStore,
	broker job.Broker,
	connections repository.MailConnectionRepository,
	messages repository.InboundMessageRepository,
	opts ...JobServiceOption,
) JobService {
	s := &jobService{store: store, broker: broker, connections: connections, messages: messages}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// statementNamesLimit is how many recent imports are read to name older
// statement jobs.
const statementNamesLimit = 200

// nameStatements fills the label of statement.extract jobs that have none
// (queued before the payload carried the file name) from their import. Best
// effort: a job whose import is gone or too old keeps an empty label.
func (s *jobService) nameStatements(ctx context.Context, trees []JobTreeView) {
	if s.statements == nil {
		return
	}
	missing := false
	for _, tree := range trees {
		for _, j := range tree.Jobs {
			if j.Type == model.JobTypeStatementExtract && j.Label == "" {
				missing = true
			}
		}
	}
	if !missing {
		return
	}
	budgetID, err := utils.BudgetIDFromContext(ctx)
	if err != nil {
		return
	}
	imports, err := s.statements.List(ctx, budgetID, statementNamesLimit)
	if err != nil {
		logger.Logger(ctx).Warn("couldn't load statement names for the job list", "error", err)
		return
	}
	names := map[uuid.UUID]string{}
	for _, imp := range imports {
		if imp.JobID != nil && access(ctx).statement(imp.ImportedBy) {
			names[*imp.JobID] = imp.FileName
		}
	}
	for _, tree := range trees {
		for i := range tree.Jobs {
			if j := &tree.Jobs[i]; j.Type == model.JobTypeStatementExtract && j.Label == "" {
				j.Label = names[j.ID]
			}
		}
	}
}

// scope reads the budget from ctx and finds the mailboxes feeding it.
func (s *jobService) scope(ctx context.Context) (job.JobScope, error) {
	budgetID, err := utils.BudgetIDFromContext(ctx)
	if err != nil {
		return job.JobScope{}, err
	}
	connections, err := s.connections.ListByBudget(ctx, budgetID)
	if err != nil {
		return job.JobScope{}, err
	}
	scope := job.JobScope{BudgetID: budgetID, Accounts: make([]string, 0, len(connections))}
	for _, c := range connections {
		scope.Accounts = append(scope.Accounts, strings.ToLower(c.Account))
	}
	return scope, nil
}

func (s *jobService) List(ctx context.Context, input JobListInput) (JobList, error) {
	list := JobList{Failures: []JobFailureView{}, Trees: []JobTreeView{}}
	if s.store == nil {
		return list, nil
	}
	list.Enabled = true

	scope, err := s.scope(ctx)
	if err != nil {
		return list, err
	}

	counts, failures, err := s.store.Overview(ctx, scope, time.Now().Add(-jobDoneWindow))
	if err != nil {
		return list, err
	}
	list.Counts = JobCountsView(counts)
	for _, f := range failures {
		failure := JobFailureView(f)
		failure.Message = ""
		list.Failures = append(list.Failures, failure)
	}

	limit := input.Limit
	if limit <= 0 {
		limit = defaultJobTreeLimit
	}
	filter := job.JobTreeFilter{
		Scope:     scope,
		Type:      input.Type,
		Queue:     input.Queue,
		ErrorCode: input.ErrorCode,
		JobID:     input.JobID,
		Since:     input.Since,
		Limit:     min(limit, maxJobTreeLimit),
		Offset:    input.Offset,
	}
	// A failing hidden job still has to be reachable from "Failing now" or by ID.
	if input.ErrorCode == "" && input.JobID == nil {
		filter.HiddenRootTypes = hiddenRootJobTypes
		filter.HideEmptySyncs = true
	}
	if input.Status == "retrying" {
		filter.Retrying = true
	} else {
		filter.Status = job.JobStatus(input.Status)
	}

	trees, total, err := s.store.ListTrees(ctx, filter)
	if err != nil {
		return list, err
	}
	list.Total = total
	for _, tree := range trees {
		view := JobTreeView{RootID: tree.Root.ID, Jobs: make([]JobSummary, 0, len(tree.Jobs))}
		for i := range tree.Jobs {
			view.Jobs = append(view.Jobs, summarizeJob(&tree.Jobs[i]))
		}
		list.Trees = append(list.Trees, view)
	}
	a := access(ctx)
	var all []*job.Job
	for _, tree := range trees {
		for k := range tree.Jobs {
			all = append(all, &tree.Jobs[k])
		}
	}
	receipts, err := s.receipts(ctx, all)
	if err != nil {
		return list, err
	}
	for i, tree := range trees {
		for k := range tree.Jobs {
			j, summary := &tree.Jobs[k], &list.Trees[i].Jobs[k]
			mine := receipts.describe(j, summary)
			if !mine && !a.inspect(j) {
				hideJobSummary(summary)
			}
		}
	}
	s.nameStatements(ctx, list.Trees)
	return list, nil
}

func (s *jobService) Get(ctx context.Context, id uuid.UUID) (JobDetail, error) {
	j, err := s.visibleJob(ctx, id)
	if err != nil {
		return JobDetail{}, err
	}
	receipts, err := s.receipts(ctx, []*job.Job{j})
	if err != nil {
		return JobDetail{}, err
	}
	summary := summarizeJob(j)
	if mine := receipts.describe(j, &summary); !mine && !access(ctx).inspect(j) {
		hideJobSummary(&summary)
		return JobDetail{JobSummary: summary, Events: []JobEventView{}}, nil
	}
	events, err := s.store.ListEvents(ctx, id)
	if err != nil {
		return JobDetail{}, err
	}

	detail := JobDetail{
		JobSummary:    summary,
		CorrelationID: j.Metadata.CorrelationID,
		OriginService: j.Metadata.OriginService,
		Payload:       j.Payload,
		Result:        j.Result,
		Events:        make([]JobEventView, 0, len(events)),
	}
	if j.LockedBy != nil {
		detail.LockedBy = *j.LockedBy
	}
	for _, e := range events {
		detail.Events = append(detail.Events, JobEventView{
			Type:       e.Type,
			Status:     e.Status,
			Attempt:    e.Attempt,
			Actor:      e.Actor,
			Error:      e.Error,
			Reason:     e.Reason,
			DurationMs: e.DurationMs,
			NextRunAt:  e.NextRunAt,
			CreatedAt:  e.CreatedAt,
		})
	}
	return detail, nil
}

// A detached mailbox can still have visible history. History alone never
// authorizes a new sync or cancellation for its remaining budgets.
func (s *jobService) mutableJob(ctx context.Context, id uuid.UUID) (*job.Job, error) {
	j, err := s.visibleJob(ctx, id)
	if err != nil {
		return nil, err
	}
	if j.BudgetID != nil && j.Type != model.JobTypeMailboxBackfill {
		return j, nil
	}
	if err := requireOwner(ctx); err != nil {
		return nil, err
	}
	if j.BudgetID == nil {
		scope, err := s.scope(ctx)
		if err != nil {
			return nil, err
		}
		if account := mailboxAccount(j); account == "" || !slices.Contains(scope.Accounts, account) {
			return nil, errs.New(errs.CodeJobNotFound, "job not found")
		}
	}
	return j, nil
}

func (s *jobService) Retry(ctx context.Context, id uuid.UUID) error {
	if _, err := s.mutableJob(ctx, id); err != nil {
		return err
	}
	_, err := s.store.RetryDead(ctx, id, jobActor(ctx))
	return err
}

func (s *jobService) Cancel(ctx context.Context, id uuid.UUID) error {
	if _, err := s.mutableJob(ctx, id); err != nil {
		return err
	}
	_, err := s.store.CancelJob(ctx, id, jobActor(ctx))
	return err
}

// maxRetryFailed bounds one "retry all", which runs in a single transaction.
const maxRetryFailed = 500

func (s *jobService) RetryFailed(ctx context.Context, errorCode string) (int, error) {
	if s.store == nil {
		return 0, errs.New(errs.CodeJobNotFound, "job not found")
	}
	scope, err := s.scope(ctx)
	if err != nil {
		return 0, err
	}
	if requireOwner(ctx) != nil {
		scope.Accounts = nil
		scope.ExcludeMailboxBackfill = true
	}
	return s.store.RetryDeadByCode(ctx, scope, errorCode, jobActor(ctx), maxRetryFailed)
}

func (s *jobService) RunAgain(ctx context.Context, id uuid.UUID) error {
	j, err := s.visibleJob(ctx, id)
	if err != nil {
		return err
	}
	if s.broker == nil || j.BudgetID == nil || j.Type != model.JobTypeMessageReceived {
		return errs.New(errs.CodeJobInvalidState, "only a message can run again")
	}
	chain, err := s.chain(ctx, j)
	if err != nil {
		return err
	}
	if latestReport(chain) == nil || slices.ContainsFunc(chain, func(j job.Job) bool { return j.Status != job.SucceededJobStatus }) {
		return errs.New(errs.CodeJobInvalidState, "This message hasn't finished yet.")
	}

	var msg model.ReceivedMessage
	if err := json.Unmarshal(j.Payload, &msg); err != nil {
		return errs.Wrap(errs.CodeJobInvalidPayload, "decode message", err)
	}
	row, err := s.inboundMessage(ctx, msg.Key(*j.BudgetID), chain)
	if err != nil {
		return err
	}
	// done -> processing; a message with no row gets one when this run reports.
	if row != nil {
		if row.Status != model.InboundMessageDone || jobByID(chain, row.ReportJobID) == nil {
			return errs.New(errs.CodeJobInvalidState, "This message has a newer run, or is waiting in Review.")
		}
		if err := s.noPayment(ctx, row); err != nil {
			return err
		}
		if err := s.moveMessage(ctx, row, model.InboundMessageProcessing); err != nil {
			return err
		}
	}

	// The stopped job's ID: a double click queues one run, not two.
	msg.RunID = j.ID.String()
	payload, err := json.Marshal(msg)
	if err != nil {
		return errs.Wrap(errs.CodeInternalError, "encode message", err)
	}
	if _, err := s.broker.Enqueue(ctx, j.Type, payload,
		job.WithQueue(j.Queue),
		job.WithBudgetID(j.BudgetID),
		job.WithIdempotencyKey(msg.IdempotencyKey(*j.BudgetID)),
		job.WithRootJobID(j.RootJobID),
		job.WithParentID(j.ParentID),
	); err != nil {
		s.undoMove(ctx, row, model.InboundMessageProcessing)
		return err
	}
	return s.store.Dismiss(ctx, jobIDs(chain))
}

// noPayment refuses a message whose payment is still there. Reading it again
// could give another amount or date, and that would be a second payment.
func (s *jobService) noPayment(ctx context.Context, row *model.InboundMessage) error {
	for _, id := range row.TransactionIDs {
		if s.review.Transactions == nil {
			return errs.New(errs.CodeInternalError, "transaction store is not configured")
		}
		txn, err := s.review.Transactions.GetById(ctx, row.BudgetID, id)
		if errors.Is(err, repository.ErrNotFound) {
			continue
		}
		if err != nil {
			return errs.Wrap(errs.CodeTransactionLookupFailed, "get the message's payment", err)
		}
		if !txn.Deleted {
			return errs.New(errs.CodeJobInvalidState, "This message already has a payment. Delete that payment first, then run it again.")
		}
	}
	return nil
}

func (s *jobService) Continue(ctx context.Context, id uuid.UUID) error {
	j, err := s.visibleJob(ctx, id)
	if err != nil {
		return err
	}
	if s.broker == nil || j.BudgetID == nil || j.Type != model.JobTypeMessageReceived {
		return errs.New(errs.CodeJobInvalidState, "only a message can continue")
	}
	chain, err := s.chain(ctx, j)
	if err != nil {
		return err
	}
	if activeJob(chain) {
		return errs.New(errs.CodeJobInvalidState, "the message is still in the pipeline")
	}
	var msg model.ReceivedMessage
	if err := json.Unmarshal(j.Payload, &msg); err != nil {
		return errs.Wrap(errs.CodeJobInvalidPayload, "decode message", err)
	}
	row, err := s.inboundMessage(ctx, msg.Key(*j.BudgetID), chain)
	if err != nil {
		return err
	}
	if row == nil || row.Status != model.InboundMessageNeedsReview || row.Review == nil || row.Review.Resume == nil {
		return errs.New(errs.CodeJobInvalidState, "the message isn't waiting for review")
	}
	report := jobByID(chain, row.ReportJobID)
	if report == nil {
		return errs.New(errs.CodeJobInvalidState, "the message's review isn't in this run")
	}

	// Moving first makes a double click lose here instead of queueing twice.
	if err := s.moveMessage(ctx, row, model.InboundMessageProcessing); err != nil {
		return err
	}
	resume := row.Review.Resume
	if _, err := s.broker.Enqueue(ctx, resume.JobType, resume.Payload,
		job.WithQueue(resume.Queue),
		job.WithBudgetID(j.BudgetID),
		job.WithIdempotencyKey(resume.IdempotencyKey),
		job.WithRootJobID(report.RootJobID),
		job.WithParentID(report.ParentID),
	); err != nil {
		s.undoMove(ctx, row, model.InboundMessageProcessing)
		return err
	}
	// The run goes on from the step that parked, so its report is over.
	return s.store.Dismiss(ctx, []uuid.UUID{report.ID})
}

func (s *jobService) Dismiss(ctx context.Context, id uuid.UUID) error {
	j, err := s.mutableJob(ctx, id)
	if err != nil {
		return err
	}
	chain, err := s.chain(ctx, j)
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
		var msg model.ReceivedMessage
		if err := json.Unmarshal(j.Payload, &msg); err != nil {
			return errs.Wrap(errs.CodeJobInvalidPayload, "decode message", err)
		}
		row, err := s.inboundMessage(ctx, msg.Key(*j.BudgetID), chain)
		if err != nil {
			return err
		}
		if row != nil && row.Status != model.InboundMessageDismissed {
			if row.Status == model.InboundMessageProcessing || jobByID(chain, row.ReportJobID) == nil {
				return errs.New(errs.CodeJobInvalidState, "the message has a newer run")
			}
			if err := s.moveMessage(ctx, row, model.InboundMessageDismissed); err != nil {
				return err
			}
		}
	}
	return s.store.Dismiss(ctx, jobIDs(chain))
}

// inboundMessage returns where a message stands, or nil if it has no row yet
// (its run hasn't reported). A message whose report predates its row, such as
// one reported while the table was being added, gets its row from that report.
func (s *jobService) inboundMessage(
	ctx context.Context,
	key model.InboundMessageKey,
	chain []job.Job,
) (*model.InboundMessage, error) {
	if s.messages == nil {
		return nil, errs.New(errs.CodeInternalError, "message store is not configured")
	}
	row, err := s.messages.Get(ctx, key)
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
	if _, err := s.messages.RecordReport(ctx, model.InboundMessageReport{
		SMSOrigin: p.Message.SMSOrigin, MailAccount: p.Message.MailAccount, Key: key, Outcome: p.Outcome, Reason: p.Reason, Review: p.Review, TransactionIDs: p.TransactionIDs,
		ReportJobID: report.ID, ReportedAt: report.CreatedAt,
	}); err != nil {
		return nil, errs.Wrap(errs.CodeJobUpdateFailed, "record message", err)
	}
	row, err = s.messages.Get(ctx, key)
	if err != nil {
		return nil, errs.Wrap(errs.CodeJobLookupFailed, "get message", err)
	}
	return row, nil
}

// moveMessage makes one move of the message state machine. It fails with
// CodeJobInvalidState when the move isn't allowed, or when another request
// moved the message first (a double click).
func (s *jobService) moveMessage(ctx context.Context, row *model.InboundMessage, to model.InboundMessageStatus) error {
	if !access(ctx).message(row) {
		return errs.New(errs.CodeJobNotFound, "message not found")
	}
	if !row.Status.CanMoveTo(to) {
		return errs.New(errs.CodeJobInvalidState, "a message that is %s can't become %s", row.Status, to)
	}
	moved, err := s.messages.Transition(ctx, row.Key(), row.ReportJobID, row.Status, to)
	if err != nil {
		return errs.Wrap(errs.CodeJobUpdateFailed, "update message", err)
	}
	if !moved {
		return errs.New(errs.CodeJobInvalidState, "the message changed; reload and try again")
	}
	return nil
}

// undoMove puts a message back after its job couldn't be queued. Best effort:
// the caller is already returning the queueing error.
func (s *jobService) undoMove(ctx context.Context, row *model.InboundMessage, from model.InboundMessageStatus) {
	if row == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := s.messages.Transition(ctx, row.Key(), row.ReportJobID, from, row.Status); err != nil {
		logger.Logger(ctx).Warn("couldn't put the message back", "status", row.Status, "error", err)
	}
}

// latestReport is the newest pipeline.report among a message's jobs.
func latestReport(chain []job.Job) *job.Job {
	var latest *job.Job
	for i := range chain {
		if chain[i].Type == model.JobTypePipelineReport && chain[i].Status == job.SucceededJobStatus &&
			(latest == nil || chain[i].CreatedAt.After(latest.CreatedAt)) {
			latest = &chain[i]
		}
	}
	return latest
}

func jobByID(jobs []job.Job, id uuid.UUID) *job.Job {
	for i := range jobs {
		if jobs[i].ID == id {
			return &jobs[i]
		}
	}
	return nil
}

// activeJob reports whether any of jobs is queued or running.
func activeJob(jobs []job.Job) bool {
	for i := range jobs {
		if jobs[i].Status == job.QueuedJobStatus || jobs[i].Status == job.RunningJobStatus {
			return true
		}
	}
	return false
}

// chain returns j and every job that followed from it.
func (s *jobService) chain(ctx context.Context, j *job.Job) ([]job.Job, error) {
	rootID := j.ID
	if j.RootJobID != nil {
		rootID = *j.RootJobID
	}
	family, err := s.store.ListByRoot(ctx, rootID)
	if err != nil {
		return nil, err
	}
	children := make(map[uuid.UUID][]job.Job, len(family))
	for i := range family {
		if family[i].ParentID != nil {
			children[*family[i].ParentID] = append(children[*family[i].ParentID], family[i])
		}
	}
	chain := []job.Job{*j}
	for i := 0; i < len(chain); i++ {
		chain = append(chain, children[chain[i].ID]...)
	}
	return chain, nil
}

func jobIDs(jobs []job.Job) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(jobs))
	for i := range jobs {
		ids = append(ids, jobs[i].ID)
	}
	return ids
}

// visibleJob loads a job the budget may see, applying the same rule as
// ListTrees: the budget's own job, one of its mailboxes' system jobs, or a
// system job that led to one of its jobs.
func (s *jobService) visibleJob(ctx context.Context, id uuid.UUID) (*job.Job, error) {
	notFound := errs.New(errs.CodeJobNotFound, "job not found")
	if s.store == nil {
		return nil, notFound
	}
	scope, err := s.scope(ctx)
	if err != nil {
		return nil, err
	}
	j, err := s.store.GetJobByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if j.BudgetID != nil {
		if *j.BudgetID != scope.BudgetID {
			return nil, notFound
		}
		return j, nil
	}
	if account := mailboxAccount(j); account != "" && slices.Contains(scope.Accounts, account) {
		return j, nil
	}

	rootID := j.ID
	if j.RootJobID != nil {
		rootID = *j.RootJobID
	}
	family, err := s.store.ListByRoot(ctx, rootID)
	if err != nil {
		return nil, err
	}
	for i := range family {
		if family[i].BudgetID != nil && *family[i].BudgetID == scope.BudgetID {
			return j, nil
		}
	}
	return nil, notFound
}

func jobActor(ctx context.Context) string {
	if userID, err := utils.UserIDFromContext(ctx); err == nil {
		return "user:" + userID.String()
	}
	return "user"
}

// mailboxAccount returns the lowercase address of a mailbox.changed job, or "".
func mailboxAccount(j *job.Job) string {
	if j.Type != model.JobTypeMailboxChanged {
		return ""
	}
	var p model.MailboxChanged
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return ""
	}
	return strings.ToLower(p.Account)
}

func summarizeJob(j *job.Job) JobSummary {
	return JobSummary{
		ID:             j.ID,
		ParentID:       j.ParentID,
		Type:           j.Type,
		Queue:          j.Queue,
		Status:         j.Status,
		Attempt:        j.Attempt,
		MaxAttempts:    j.MaxAttempts,
		Label:          jobLabel(j),
		Source:         messageSource(j),
		StatementRows:  statementRows(j),
		TransactionIDs: createdTransactions(j),
		AgentRunID:     j.AgentRunID,
		Usage:          j.Usage,
		Progress:       j.Progress,
		LastError:      j.LastError,
		RunAt:          j.RunAt,
		StartedAt:      j.StartedAt,
		CompletedAt:    j.CompletedAt,
		CreatedAt:      j.CreatedAt,
	}
}

// statementRows reads how many rows a finished statement.extract found, from
// its result.
func statementRows(j *job.Job) *int {
	if j.Type != model.JobTypeStatementExtract || j.Status != job.SucceededJobStatus || len(j.Result) == 0 {
		return nil
	}
	var r struct {
		Rows *int `json:"rows"`
	}
	if err := json.Unmarshal(j.Result, &r); err != nil {
		return nil
	}
	return r.Rows
}

// createdTransactions reads the transactions a finished transaction.create
// made or found, from its result.
func createdTransactions(j *job.Job) []uuid.UUID {
	if j.Type != model.JobTypeTransactionCreate || j.Status != job.SucceededJobStatus || len(j.Result) == 0 {
		return nil
	}
	var r model.TransactionCreateResult
	if err := json.Unmarshal(j.Result, &r); err != nil {
		return nil
	}
	return r.TransactionIDs
}

// messageSource says where a message.received job came from, or "".
func messageSource(j *job.Job) string {
	if j.Type != model.JobTypeMessageReceived {
		return ""
	}
	var p model.ReceivedMessage
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return ""
	}
	return p.Source
}

// jobLabel names a job in the list: what a message, mailbox or statement job is
// about, and how a message ended. The other steps sit under their message's label.
func jobLabel(j *job.Job) string {
	switch j.Type {
	case model.JobTypeMailboxChanged:
		var p model.MailboxChanged
		if err := json.Unmarshal(j.Payload, &p); err == nil {
			return p.Account
		}
	case model.JobTypeMailboxBackfill:
		var p model.MailboxBackfill
		if err := json.Unmarshal(j.Payload, &p); err == nil {
			return p.Account
		}
	case model.JobTypeMessageReceived:
		var p model.ReceivedMessage
		if err := json.Unmarshal(j.Payload, &p); err == nil {
			if p.Subject != "" {
				return p.Subject
			}
			return p.Sender
		}
	case model.JobTypeStatementExtract:
		var p model.StatementJobRef
		if err := json.Unmarshal(j.Payload, &p); err == nil {
			return p.FileName
		}
	case model.JobTypePipelineReport:
		var p model.PipelineReportPayload
		if err := json.Unmarshal(j.Payload, &p); err == nil {
			return string(p.Outcome)
		}
	}
	return ""
}

// Inspect is an alternate reader of the original message. Statement jobs can
// contain complete files and old plaintext passwords. Always use File instead.
func (a documentAccess) inspect(j *job.Job) bool {
	switch j.Type {
	case model.JobTypeMessageReceived, model.JobTypeMessageExtract, model.JobTypeMessageVerify, model.JobTypeMessageLookup, model.JobTypeMessagePredict, model.JobTypeTransactionCreate, model.JobTypeBillRead, model.JobTypeBillSave, model.JobTypeRefundSave, model.JobTypePipelineReport:

		var envelope struct {
			Message model.ReceivedMessage `json:"message"`
		}
		if j.Type == model.JobTypeMessageReceived {
			if json.Unmarshal(j.Payload, &envelope.Message) != nil {
				return false
			}
		} else if json.Unmarshal(j.Payload, &envelope) != nil {
			return false
		}
		m := envelope.Message
		switch m.Source {
		case model.MessageSourceSMS:
			return a.sms(m.SMSOrigin)
		case model.MessageSourceEmail:
			return a.email(m.MailAccount)
		case model.MessageSourceAPI:
			return true
		default:
			return m.Source == "" && a.email("")
		}
	case model.JobTypeTransactionLearn:
		var learn model.TransactionLearnPayload
		if json.Unmarshal(j.Payload, &learn) != nil {
			return false
		}
		if learn.Source != nil && learn.Source.Kind == "SMS" {
			return a.sms(learn.Source.SMSOrigin)
		}
		return a.email("") && len(a.mailOwners) == 0
	case model.JobTypeMailboxChanged, model.JobTypeMailboxBackfill, model.JobTypeMailboxStartWatch:
		return a.email("") && len(a.mailOwners) == 0
	default:
		return false
	}
}
func hideJobSummary(summary *JobSummary) {
	summary.Label = ""
	summary.LastError = ""
	summary.Progress = nil
	summary.Private = true
}
