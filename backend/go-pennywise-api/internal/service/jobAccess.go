package service

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// budgetJobs finds the jobs a budget may see and change.
type budgetJobs struct {
	store       job.JobStore // nil when JOB_DRIVER is unset or memory
	connections repository.MailConnectionRepository
}

// scope reads the budget from ctx and finds the mailboxes feeding it.
func (s budgetJobs) scope(ctx context.Context) (job.JobScope, error) {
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

// visible loads a job the budget may see, applying the same rule as
// ListTrees: the budget's own job, one of its mailboxes' system jobs, or a
// system job that led to one of its jobs.
func (s budgetJobs) visible(ctx context.Context, id uuid.UUID) (*job.Job, error) {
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

	family, err := s.store.ListByRoot(ctx, rootID(j))
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(family, func(f job.Job) bool { return f.BudgetID != nil && *f.BudgetID == scope.BudgetID }) {
		return j, nil
	}
	return nil, notFound
}

// mutable is visible for a change. A detached mailbox can still have visible history. History alone never
// authorizes a new sync or cancellation for its remaining budgets.
func (s budgetJobs) mutable(ctx context.Context, id uuid.UUID) (*job.Job, error) {
	j, err := s.visible(ctx, id)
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

// chain returns j and every job that followed from it.
func (s budgetJobs) chain(ctx context.Context, j *job.Job) ([]job.Job, error) {
	family, err := s.store.ListByRoot(ctx, rootID(j))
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

// rootID is the job at the top of j's tree: j itself when nothing queued it.
func rootID(j *job.Job) uuid.UUID {
	if j.RootJobID != nil {
		return *j.RootJobID
	}
	return j.ID
}

func jobIDs(jobs []job.Job) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(jobs))
	for i := range jobs {
		ids = append(ids, jobs[i].ID)
	}
	return ids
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
	return slices.ContainsFunc(jobs, func(j job.Job) bool {
		return j.Status == job.QueuedJobStatus || j.Status == job.RunningJobStatus
	})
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
	return strings.ToLower(decoded[model.MailboxChanged](j.Payload).Account)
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

// Inspect is an alternate reader of the original message. Statement jobs can
// contain complete files and old plaintext passwords. Always use File instead.
func (a documentAccess) inspect(j *job.Job) bool {
	switch j.Type {
	case model.JobTypeMessageReceived, model.JobTypeMessageExtract, model.JobTypeMessageVerify, model.JobTypeMessageLookup, model.JobTypeMessagePredict, model.JobTypeTransactionCreate, model.JobTypeBillRead, model.JobTypeBillSave, model.JobTypeRefundSave, model.JobTypeReceiptEmail, model.JobTypeReceiptMatch, model.JobTypePipelineReport:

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
	case model.JobTypeJobsPrune:
		// Only a number of days in and a count out.
		return true
	default:
		return false
	}
}
