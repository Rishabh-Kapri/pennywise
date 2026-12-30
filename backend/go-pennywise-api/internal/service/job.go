package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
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

// JobQueries shows the budget's jobs.
type JobQueries struct {
	jobs budgetJobs
	// statements names statement jobs queued before their payload carried
	// the file name.
	statements repository.StatementImportRepository
	uploads    repository.ReceiptUploadRepository
	reads      repository.ReceiptReadRepository
	usage      sentRequests
	payments   repository.TransactionRepository
}

type sentRequests interface {
	Requests(ctx context.Context, budgetID, runID uuid.UUID) ([]model.LLMSentRequest, error)
}

// hiddenRootJobTypes are jobs that only add noise as their own entry in the
// list. Inside a message's pipeline they're still shown.
var hiddenRootJobTypes = []string{model.JobTypeTransactionLearn, model.JobTypeReceiptRemember, model.JobTypePaymentRemember}

func (s *JobQueries) List(ctx context.Context, input JobListInput) (JobList, error) {
	list := JobList{Failures: []JobFailureView{}, Trees: []JobTreeView{}}
	if s.jobs.store == nil {
		return list, nil
	}
	list.Enabled = true

	scope, err := s.jobs.scope(ctx)
	if err != nil {
		return list, err
	}

	counts, failures, err := s.jobs.store.Overview(ctx, scope, time.Now().Add(-jobDoneWindow))
	if err != nil {
		return list, err
	}
	list.Counts = JobCountsView(counts)
	for _, f := range failures {
		failure := JobFailureView(f)
		failure.Message = ""
		list.Failures = append(list.Failures, failure)
	}

	filter := job.JobTreeFilter{
		Scope:     scope,
		Type:      input.Type,
		Queue:     input.Queue,
		ErrorCode: input.ErrorCode,
		JobID:     input.JobID,
		Since:     input.Since,
		Limit:     pageLimit(input.Limit, defaultJobTreeLimit, maxJobTreeLimit),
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

	trees, total, err := s.jobs.store.ListTrees(ctx, filter)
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

// statementNamesLimit is how many recent imports are read to name older
// statement jobs.
const statementNamesLimit = 200

// nameStatements fills the label of statement.extract jobs that have none
// (queued before the payload carried the file name) from their import. Best
// effort: a job whose import is gone or too old keeps an empty label.
func (s *JobQueries) nameStatements(ctx context.Context, trees []JobTreeView) {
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

func (s *JobQueries) Get(ctx context.Context, id uuid.UUID) (JobDetail, error) {
	j, err := s.jobs.visible(ctx, id)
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
	events, err := s.jobs.store.ListEvents(ctx, id)
	if err != nil {
		return JobDetail{}, err
	}

	detail := JobDetail{
		JobSummary:    summary,
		CorrelationID: j.Metadata.CorrelationID,
		OriginService: j.Metadata.OriginService,
		Payload:       j.Payload,
		Result:        j.Result,
		Message:       messageView(j),
		Events:        make([]JobEventView, 0, len(events)),
	}
	if s.usage != nil && j.AgentRunID != nil {
		if detail.Sent, err = s.usage.Requests(ctx, utils.MustBudgetID(ctx), *j.AgentRunID); err != nil {
			return JobDetail{}, err
		}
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
