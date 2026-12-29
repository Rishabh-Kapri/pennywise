package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// savedSchedules keeps schedules the way the database does: one that is on
// keeps its next run.
type savedSchedules struct {
	job.ScheduleStore
	byName map[string]*job.JobSchedule
}

func (f *savedSchedules) EnsureSchedule(_ context.Context, s job.JobSchedule) error {
	if old := f.byName[s.Name]; old != nil && old.Enabled {
		s.NextRunAt = old.NextRunAt
	}
	s.Enabled = true
	f.byName[s.Name] = &s
	return nil
}

func (f *savedSchedules) DisableSchedule(_ context.Context, name string) error {
	if s := f.byName[name]; s != nil {
		s.Enabled = false
	}
	return nil
}

func (f *savedSchedules) ListSchedules(_ context.Context, scope job.ScheduleScope) (out []job.ScheduleOverview, _ error) {
	for _, s := range f.byName {
		if s.BudgetID != nil && *s.BudgetID == scope.BudgetID {
			out = append(out, job.ScheduleOverview{JobSchedule: *s})
		}
	}
	return out, nil
}

func TestJobCleanupIsOffUntilTheOwnerTurnsItOn(t *testing.T) {
	budget := uuid.New()
	as := func(role model.BudgetRole) context.Context {
		return utils.WithBudgetRole(ownerAccessContext(budget), role)
	}
	schedules := &savedSchedules{byName: map[string]*job.JobSchedule{}}
	svc := &JobCleanup{schedules: schedules}
	list := NewJobScheduleService(schedules, &fakeScheduleConnections{}, svc)

	shown, err := list.List(as(model.BudgetRoleOwner))
	require.NoError(t, err)
	require.Equal(t, JobCleanupSettings{KeepDays: 30, Every: "12h"}, shown.Cleanup.JobCleanupSettings)
	require.True(t, shown.Cleanup.CanEdit)
	require.Empty(t, schedules.byName, "looking creates nothing")

	on := JobCleanupSettings{Enabled: true, KeepDays: 90, Every: "week"}
	_, err = svc.Set(as(model.BudgetRoleEditor), on)
	require.Error(t, err)
	view, err := svc.Set(as(model.BudgetRoleOwner), on)
	require.NoError(t, err)
	require.Equal(t, on, view.JobCleanupSettings)
	saved := schedules.byName[model.JobsPruneScheduleName(budget)]
	require.Equal(t, budget, *saved.BudgetID)
	require.JSONEq(t, `{"keepDays":90}`, string(saved.Payload))

	// Running it more often moves the next run closer.
	weekly := *view.NextRunAt
	on.Every = "12h"
	view, err = svc.Set(as(model.BudgetRoleOwner), on)
	require.NoError(t, err)
	require.False(t, view.NextRunAt.After(weekly))
	require.LessOrEqual(t, time.Until(*view.NextRunAt), 12*time.Hour)

	shown, err = list.List(as(model.BudgetRoleEditor))
	require.NoError(t, err)
	require.False(t, shown.Cleanup.CanEdit)
	require.Empty(t, shown.Schedules, "shown apart from the rest")

	on.Enabled = false
	view, err = svc.Set(as(model.BudgetRoleOwner), on)
	require.NoError(t, err)
	require.Equal(t, on, view.JobCleanupSettings, "its choices are kept for next time")
	require.Nil(t, view.NextRunAt)

	for _, bad := range []JobCleanupSettings{{Enabled: true, KeepDays: 1, Every: "12h"}, {Enabled: true, KeepDays: 30, Every: "hour"}} {
		_, err = svc.Set(as(model.BudgetRoleOwner), bad)
		require.Error(t, err)
	}
}

type pruneStore struct {
	job.JobStore
	batches []int
	scope   job.JobScope
	before  time.Time
}

func (f *pruneStore) Prune(_ context.Context, scope job.JobScope, before time.Time, _ int) (n int, _ error) {
	f.scope, f.before = scope, before
	if len(f.batches) > 0 {
		n, f.batches = f.batches[0], f.batches[1:]
	}
	return n, nil
}

func TestJobCleanupRunsUntilNothingIsOld(t *testing.T) {
	budget := uuid.New()
	store := &pruneStore{batches: []int{366, 78}}
	svc := &JobCleanup{jobs: budgetJobs{store: store, connections: fakeConnections{accounts: []string{"Me@Gmail.com"}}}}
	n, err := svc.Run(ownerAccessContext(budget), 60)
	require.NoError(t, err)
	require.Equal(t, 444, n)
	require.Equal(t, job.JobScope{BudgetID: budget, Accounts: []string{"me@gmail.com"}}, store.scope)
	require.WithinDuration(t, time.Now().AddDate(0, 0, -60), store.before, time.Minute)

	store.batches = []int{5}
	_, err = svc.Run(ownerAccessContext(budget), 0)
	require.Error(t, err, "a payload without days clears nothing")
	require.Len(t, store.batches, 1)
}
