package job

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// ScheduleStore keeps recurring job definitions (job_schedules).
type ScheduleStore interface {
	// EnsureSchedule creates the schedule named s.Name, or turns it back on
	// with s.NextRunAt. One that's already on keeps its next run.
	EnsureSchedule(ctx context.Context, s JobSchedule) error
	// DisableSchedule stops the named schedule. A name that doesn't exist is
	// not an error.
	DisableSchedule(ctx context.Context, name string) error
	// ListDueSchedules returns enabled schedules whose next run has passed.
	ListDueSchedules(ctx context.Context, now time.Time, limit int) ([]JobSchedule, error)
	// AdvanceSchedule moves a schedule from its run at from to the one at to.
	// If another scheduler already moved it, nothing changes.
	AdvanceSchedule(ctx context.Context, id uuid.UUID, from, to time.Time) error
	// ListSchedules returns the schedules scope can see, each with its latest
	// run. Enabled ones come first, soonest next run first.
	ListSchedules(ctx context.Context, scope ScheduleScope) ([]ScheduleOverview, error)
}

type JobSchedule struct {
	ID        uuid.UUID
	Name      string
	BudgetID  *uuid.UUID
	Type      string
	Queue     string
	Payload   []byte
	Cron      string
	Timezone  string
	Enabled   bool
	NextRunAt time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt *time.Time
}

// ScheduleScope is what one budget can see: its own schedules, and the system
// schedules named in SystemNames (those have no budget).
type ScheduleScope struct {
	BudgetID    uuid.UUID
	SystemNames []string
}

// ScheduleRun is the job a schedule queued for one tick.
type ScheduleRun struct {
	JobID        uuid.UUID
	Status       JobStatus
	ScheduledFor time.Time
	CompletedAt  *time.Time
	LastError    string
}

// ScheduleOverview is a schedule and its latest run, nil if it hasn't run.
type ScheduleOverview struct {
	JobSchedule
	LastRun *ScheduleRun
}
