package job

import (
	"time"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/google/uuid"
)

type EnqueueOptions struct {
	BudgetID *uuid.UUID
	Type     string
	// Queue the job goes to. Required: there is no default routing, the
	// producer always names it (WithQueue).
	Queue          string
	IdempotencyKey string
	Payload        []byte
	Priority       int
	MaxAttempts    int
	RunAt          time.Time
	RootJobID      *uuid.UUID
	ParentID       *uuid.UUID
	ScheduleID     *uuid.UUID
	ScheduledFor   *time.Time // when this job should be run at, only for scheduled jobs
}

type EnqueueOption func(*EnqueueOptions)

func WithBudgetID(id *uuid.UUID) EnqueueOption {
	return func(opts *EnqueueOptions) {
		opts.BudgetID = id
	}
}

// WithIdempotencyKey makes a second Enqueue with the same (queue, type, key)
// return the first job instead of creating another.
func WithIdempotencyKey(key string) EnqueueOption {
	return func(opts *EnqueueOptions) {
		opts.IdempotencyKey = key
	}
}

// WithQueue sets the queue the job goes to. Every Enqueue needs it. To send
// one job type to several queues, enqueue once per queue.
func WithQueue(q string) EnqueueOption {
	return func(opts *EnqueueOptions) {
		opts.Queue = q
	}
}

func WithRootJobID(id *uuid.UUID) EnqueueOption {
	return func(opts *EnqueueOptions) {
		opts.RootJobID = id
	}
}

func WithParentID(id *uuid.UUID) EnqueueOption {
	return func(opts *EnqueueOptions) {
		opts.ParentID = id
	}
}

// WithRunAt keeps the job in the queue until then.
func WithRunAt(at time.Time) EnqueueOption {
	return func(opts *EnqueueOptions) {
		opts.RunAt = at
	}
}

// WithSchedule marks a job as one schedule's tick. A tick is enqueued at most
// once, even with two schedulers.
func WithSchedule(id uuid.UUID, at time.Time) EnqueueOption {
	return func(opts *EnqueueOptions) {
		opts.ScheduleID = &id
		opts.ScheduledFor = &at
	}
}

type EnqueueResult struct {
	JobID     uuid.UUID
	Duplicate bool // true = Idempotency key matched an existing job
}

func ResolveEnqueueOptions(jobType string, payload []byte, opts ...EnqueueOption) (EnqueueOptions, error) {
	o := EnqueueOptions{Type: jobType, Payload: payload, MaxAttempts: 3, RunAt: time.Now()}
	for _, opt := range opts {
		opt(&o)
	}
	if o.Type == "" {
		return o, errs.New(errs.CodeJobInvalidOption, "empty type")
	}
	if o.Queue == "" {
		return o, errs.New(errs.CodeJobInvalidOption, "job type %q has no queue (job.WithQueue)", o.Type)
	}
	if o.MaxAttempts < 1 {
		o.MaxAttempts = 1
	}
	return o, nil
}
