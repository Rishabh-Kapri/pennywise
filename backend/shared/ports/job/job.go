package job

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
)

type JobStatus string

const (
	QueuedJobStatus    JobStatus = "queued"
	RunningJobStatus   JobStatus = "running"
	CancelledJobStatus JobStatus = "cancelled"
	SucceededJobStatus JobStatus = "succeeded"
	DeadJobStatus      JobStatus = "dead"
)

type Job struct {
	ID             uuid.UUID
	BudgetID       *uuid.UUID // nil for system jobs
	Type           string     // what type of job this is, eg, email.process, learn.txn etc
	Queue          string     // the queue a worker claims it from (model.Queue*)
	IdempotencyKey string     // unique per (Type, IdempotencyKey)
	Payload        []byte     // the input
	Status         JobStatus
	Priority       int // higher runs first
	MaxAttempts    int
	Attempt        int
	// Metadata is the request metadata captured from the enqueuing ctx
	// (MetadataFromContext); the runner restores it with Metadata.Context so
	// a job and every job it spawns log under the same correlation ID.
	Metadata Metadata

	RootJobID    *uuid.UUID // the job that started it all, nil for root
	ParentID     *uuid.UUID // the previous step
	ScheduleID   *uuid.UUID // for a cron job, its schedule config.
	ScheduledFor *time.Time

	Progress json.RawMessage // updated while running
	Result   json.RawMessage // the final output fo the step

	// AgentRunID is the agent run a pipeline step that calls models recorded
	// (one per job; retries add to it). Nil for jobs that call no model.
	AgentRunID *uuid.UUID
	// Usage totals the model calls of AgentRunID, read from llm_usage. Only
	// JobStore's reads fill it; nil when the job has no run.
	Usage *ModelUsage

	RunAt       time.Time // when this job is scheduled at
	StartedAt   *time.Time
	CompletedAt *time.Time
	LockedAt    *time.Time // time at which the worked picked the job
	LockedBy    *string    // which worker picked the job
	LastError   string

	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt *time.Time
}

// ModelUsage is what a job's model calls used (see model.ModelUsage).
type ModelUsage = model.ModelUsage

// the data telling which worker owns the job
type Claim struct {
	JobID    uuid.UUID
	WorkerID string
	Attempt  int
	// Who to tell about changes (see Update). Ownership checks don't use them.
	BudgetID *uuid.UUID
	Type     string
}

// Progress is what a running job is doing now, stored in jobs.progress.
type Progress struct {
	Message string `json:"message,omitempty"`
	Current int    `json:"current,omitempty"`
	Total   int    `json:"total,omitempty"`
}

// Update says a job changed. BudgetID is nil for a system job.
type Update struct {
	JobID    uuid.UUID       `json:"jobId"`
	BudgetID *uuid.UUID      `json:"budgetId,omitempty"`
	Type     string          `json:"type"`
	Status   JobStatus       `json:"status"`
	Progress json.RawMessage `json:"progress,omitempty"`
}

// Notifier announces job changes across services. Delivery is best effort, so
// watchers treat an update as a hint to look again, not as the job's state.
type Notifier interface {
	Notify(ctx context.Context, update Update) error
}

// UpdateSource delivers every service's job changes. Listen blocks until ctx
// is cancelled. It calls missed when it is listening again after a gap, since
// updates sent meanwhile are gone.
type UpdateSource interface {
	Listen(ctx context.Context, handle func(Update), missed func()) error
}

// ErrCannotWatch is Watch's answer from a broker with no way to tell.
var ErrCannotWatch = errors.New("this broker can't say when a job is queued")

// Watcher is a Broker that says when there is work, so that idle workers don't
// have to keep asking.
type Watcher interface {
	// Watch calls wake once it is listening, and whenever a job is queued on
	// one of queues. It returns when ctx is done or the connection is lost.
	Watch(ctx context.Context, queues []string, wake func()) error
	// NextDue is how long until the next queued job of these queues and types
	// is due, negative when it already is, or nil when there is none.
	NextDue(ctx context.Context, queues, types []string) (*time.Duration, error)
}

// Enqueuer puts jobs on a queue.
type Enqueuer interface {
	// Enqueue creates a job, or returns the existing one's ID for a duplicate.
	Enqueue(ctx context.Context, jobType string, payload []byte, opts ...EnqueueOption) (EnqueueResult, error)
}

// ClaimBroker is what a worker needs: it claims a job and reports how it went.
type ClaimBroker interface {
	// ClaimJob claims the next due job from any of queues, highest priority
	// first, then oldest. Jobs on other queues are never returned, so a worker
	// only sees work it has handlers for. When types is non-empty, only jobs of
	// those types are claimed, so a job with no handler on this worker stays
	// queued for one that has it.
	ClaimJob(ctx context.Context, queues []string, types []string, workerID string) (*Job, error)
	Heartbeat(ctx context.Context, claim Claim) error
	// ReleaseClaim hands a claimed job back to the queue without using up the
	// attempt: the worker stopped it (shutdown), the job didn't fail.
	ReleaseClaim(ctx context.Context, claim Claim, reason string) error
	// Postpone is ReleaseClaim for a job that can't run before runAt: something
	// it needs isn't there yet. reason is kept as its last error.
	Postpone(ctx context.Context, claim Claim, reason string, runAt time.Time) error
	UpdateProgress(ctx context.Context, claim Claim, progress json.RawMessage) error
	MarkCompleted(ctx context.Context, claim Claim, result json.RawMessage, duration time.Duration) error
	MarkPending(ctx context.Context, job *Job, claim Claim, lastError string, runAt time.Time) error
	MarkDead(ctx context.Context, claim Claim, lastError string, reason string) error
}

// Reaper recovers jobs whose worker went away.
type Reaper interface {
	// Reaper: running jobs with no heartbeat for stateThreshold go back to queued
	// or dead if attempts are used up.
	// It returns the jobs it moved, with their new status.
	RequeueStaleRunning(ctx context.Context, staleThreshold time.Duration, reaperID string) ([]ReapedJob, error)
}

type Broker interface {
	Enqueuer
	ClaimBroker
	Reaper
}

// ReapedJob is one job the reaper moved: back to queued, or to dead when its
// attempts were used up.
type ReapedJob struct {
	JobID    uuid.UUID
	BudgetID *uuid.UUID
	Type     string
	Attempt  int
	Status   JobStatus // QueuedJobStatus or DeadJobStatus
	LockedBy string    // the worker that stopped heartbeating
}

type JobLog interface {
	Append(ctx context.Context, e JobEvent) error
}

type JobEventType string

const (
	EventEnqueued       JobEventType = "enqueued"
	EventClaimed        JobEventType = "claimed"
	EventRetryScheduled JobEventType = "retry_scheduled"
	EventReaped         JobEventType = "reaped"
	EventCompleted      JobEventType = "completed"
	EventDead           JobEventType = "dead"
	EventCancelled      JobEventType = "cancelled"
	EventManualRetry    JobEventType = "manual_retry"
)

type JobEvent struct {
	ID         int64
	JobID      uuid.UUID
	Type       JobEventType
	Status     JobStatus
	Attempt    int
	Actor      string // cipher-worker-1, reaper, admin
	Error      string
	Reason     string
	DurationMs *int64
	NextRunAt  *time.Time
	CreatedAt  time.Time
	DeletedAt  *time.Time
}
