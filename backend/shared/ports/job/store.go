package job

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// handles the job definitions (only postgres for now)
// JobScope is what one budget may see: its own jobs, the system jobs of the
// mailboxes feeding it, and system jobs that led to its jobs.
type JobScope struct {
	BudgetID               uuid.UUID
	Accounts               []string // lowercase addresses of the budget's mail connections
	ExcludeMailboxBackfill bool     // RetryDeadByCode must skip owner-only backfills for editors.
}

// JobTreeFilter picks job trees. A tree matches when any job in it matches, so
// filtering on "dead" still returns the whole tree around the dead job.
type JobTreeFilter struct {
	Scope     JobScope
	Status    JobStatus
	Retrying  bool // queued again after a failed attempt
	Type      string
	Queue     string
	ErrorCode string // a job failing with this code (JobFailure.Code)
	// HiddenRootTypes leaves out trees whose root is one of these types. A job
	// of the type inside another tree stays.
	HiddenRootTypes []string
	// HideEmptySyncs leaves out finished mailbox jobs with nothing under them
	// for this budget, and from the total too.
	HideEmptySyncs bool
	JobID          *uuid.UUID
	Since          *time.Time
	Limit          int
	Offset         int
}

// JobTree is a job with no root and everything it led to, oldest first. Jobs
// includes the root and leaves out other budgets' jobs under a shared root.
type JobTree struct {
	Root Job
	Jobs []Job
}

// JobCounts counts a scope's jobs by state. Done covers the overview's window;
// the others are what's happening now.
type JobCounts struct {
	Running  int
	Queued   int
	Retrying int
	Failed   int
	Done     int
}

// JobFailure is one cause of current failures: dead or retrying jobs grouped by
// the error code at the start of their last error.
type JobFailure struct {
	Code     string
	Message  string // the most recent error with this code
	Count    int
	LastSeen time.Time
}

// JobReader reads jobs, their history and their totals.
type JobReader interface {
	GetJobByID(ctx context.Context, id uuid.UUID) (*Job, error)
	ListByRoot(ctx context.Context, rootID uuid.UUID) (jobs []Job, err error)
	// ListChildren lists the jobs parentID queued, oldest first. rootID is the
	// parent's root (the parent itself when it has none), for the index.
	ListChildren(ctx context.Context, rootID, parentID uuid.UUID) ([]Job, error)
	// ListTrees lists the scope's job trees, newest first. total counts every
	// matching tree, not just this page.
	ListTrees(ctx context.Context, filter JobTreeFilter) (trees []JobTree, total int, err error)
	// Overview sums up the scope's jobs. Done counts jobs finished since since.
	Overview(ctx context.Context, scope JobScope, since time.Time) (JobCounts, []JobFailure, error)
	// ListEvents returns a job's history, oldest first.
	ListEvents(ctx context.Context, jobID uuid.UUID) ([]JobEvent, error)
}

// JobControl changes jobs no worker holds, on a person's request.
type JobControl interface {
	CancelJob(ctx context.Context, jobID uuid.UUID, actor string) (*Job, error)
	RetryDead(ctx context.Context, jobID uuid.UUID, actor string) (*Job, error)
	// RetryDeadByCode queues the scope's dead jobs whose last error starts with
	// code again, at most limit of them, and returns how many it queued.
	RetryDeadByCode(ctx context.Context, scope JobScope, code, actor string, limit int) (int, error)
	// Dismiss soft-deletes the jobs that have finished. Their idempotency keys
	// stay, so a dismissed message isn't imported again.
	Dismiss(ctx context.Context, jobIDs []uuid.UUID) error
	// Prune clears what the scope's finished jobs held (payload, result,
	// history, the text sent to models) once nothing in their tree has changed
	// since before. It does at most trees trees and returns how many jobs it
	// cleared. The rows stay, hidden, for their idempotency keys.
	Prune(ctx context.Context, scope JobScope, before time.Time, trees int) (int, error)
}

type JobStore interface {
	JobReader
	JobControl
}
