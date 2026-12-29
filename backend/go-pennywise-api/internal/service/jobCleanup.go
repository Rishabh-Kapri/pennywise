package service

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// cleanupKeepDays and cleanupCrons are what the owner can choose from. The
// first of each is the default.
var (
	cleanupKeepDays = []int{30, 60, 90, 180, 365}
	cleanupCrons    = []struct{ every, cron string }{
		{"12h", "0 */12 * * *"},
		{"day", "0 0 * * *"},
		{"week", "0 0 * * 0"},
	}
)

const (
	cleanupTimezone = "UTC"
	// cleanupBatch is how many job trees go in one statement, so none holds
	// many rows for long.
	cleanupBatch = 200
)

// JobCleanupSettings are the owner's choices. Off until they turn it on.
type JobCleanupSettings struct {
	Enabled  bool   `json:"enabled"`
	KeepDays int    `json:"keepDays"`
	Every    string `json:"every"` // 12h, day or week
}

// JobCleanupView is the settings with when it runs.
type JobCleanupView struct {
	JobCleanupSettings
	// CanEdit: only the owner decides, since what is cleared is gone for everyone.
	CanEdit   bool                `json:"canEdit"`
	NextRunAt *time.Time          `json:"nextRunAt,omitempty"`
	LastRun   *JobScheduleRunView `json:"lastRun,omitempty"`
}

// JobCleanup clears a budget's old finished jobs on a schedule.
type JobCleanup struct {
	jobs      budgetJobs
	schedules job.ScheduleStore // nil without a job queue
}

// view reads the settings off the budget's schedule, nil if it never had one.
func (s *JobCleanup) view(ctx context.Context, schedule *job.ScheduleOverview) *JobCleanupView {
	view := &JobCleanupView{
		JobCleanupSettings: JobCleanupSettings{KeepDays: cleanupKeepDays[0], Every: cleanupCrons[0].every},
		CanEdit:            requireOwner(ctx) == nil,
	}
	if schedule == nil {
		return view
	}
	view.Enabled = schedule.Enabled
	if days := decoded[model.JobsPrune](schedule.Payload).KeepDays; days > 0 {
		view.KeepDays = days
	}
	for _, c := range cleanupCrons {
		if c.cron == schedule.Cron {
			view.Every = c.every
		}
	}
	if view.Enabled {
		view.NextRunAt = &schedule.NextRunAt
	}
	view.LastRun = scheduleRunView(schedule.LastRun)
	return view
}

// Set saves the owner's choice. A change moves the next run to the new time.
func (s *JobCleanup) Set(ctx context.Context, in JobCleanupSettings) (*JobCleanupView, error) {
	if err := requireOwner(ctx); err != nil {
		return nil, err
	}
	if s.schedules == nil {
		return nil, errs.New(errs.CodeInvalidArgument, "the job queue is off, so nothing runs on a schedule")
	}
	at := slices.IndexFunc(cleanupCrons, func(c struct{ every, cron string }) bool { return c.every == in.Every })
	if at < 0 || !slices.Contains(cleanupKeepDays, in.KeepDays) {
		return nil, errs.New(errs.CodeInvalidArgument, "choose how long to keep jobs and how often to clear them")
	}
	budgetID, err := utils.BudgetIDFromContext(ctx)
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(model.JobsPrune{KeepDays: in.KeepDays})
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "encode job cleanup", err)
	}
	next, err := jobrunner.NextCronRun(cleanupCrons[at].cron, cleanupTimezone, time.Now())
	if err != nil {
		return nil, err
	}
	name := model.JobsPruneScheduleName(budgetID)
	// Off first: a schedule that is on keeps its old next run.
	if err := s.schedules.DisableSchedule(ctx, name); err != nil {
		return nil, err
	}
	if err := s.schedules.EnsureSchedule(ctx, job.JobSchedule{
		Name: name, BudgetID: &budgetID, Type: model.JobTypeJobsPrune, Queue: model.QueuePennywise,
		Payload: payload, Cron: cleanupCrons[at].cron, Timezone: cleanupTimezone, NextRunAt: next,
	}); err != nil {
		return nil, err
	}
	if !in.Enabled {
		if err := s.schedules.DisableSchedule(ctx, name); err != nil {
			return nil, err
		}
	}
	list, err := s.schedules.ListSchedules(ctx, job.ScheduleScope{BudgetID: budgetID})
	if err != nil {
		return nil, err
	}
	return s.view(ctx, cleanupSchedule(list)), nil
}

func cleanupSchedule(list []job.ScheduleOverview) *job.ScheduleOverview {
	at := slices.IndexFunc(list, func(s job.ScheduleOverview) bool { return s.Type == model.JobTypeJobsPrune })
	if at < 0 {
		return nil
	}
	return &list[at]
}

// Run clears the budget's jobs that finished over keepDays ago and returns how
// many. Stopped halfway, the next run does the rest.
func (s *JobCleanup) Run(ctx context.Context, keepDays int) (int, error) {
	// A payload that lost its days must not clear everything.
	if keepDays < cleanupKeepDays[0] {
		return 0, errs.New(errs.CodeJobInvalidPayload, "job cleanup keeps at least %d days", cleanupKeepDays[0])
	}
	scope, err := s.jobs.scope(ctx)
	if err != nil {
		return 0, err
	}
	before, cleared := time.Now().AddDate(0, 0, -keepDays), 0
	for {
		n, err := s.jobs.store.Prune(ctx, scope, before, cleanupBatch)
		if err != nil || n == 0 {
			return cleared, err
		}
		cleared += n
	}
}
