package jobrunner

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/adapters/memory"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/stretchr/testify/require"
)

// watchedBroker says when a job is queued, until its connection is broken.
type watchedBroker struct {
	job.Broker
	queued chan struct{}
	broken chan struct{}
	due    atomic.Pointer[time.Duration]
	claims atomic.Int32
}

func newWatchedBroker() *watchedBroker {
	return &watchedBroker{Broker: memory.NewMemoryJobBrokerAdapter(), queued: make(chan struct{}), broken: make(chan struct{})}
}

func (b *watchedBroker) ClaimJob(ctx context.Context, queues, types []string, worker string) (*job.Job, error) {
	b.claims.Add(1)
	return b.Broker.ClaimJob(ctx, queues, types, worker)
}

func (b *watchedBroker) Watch(ctx context.Context, _ []string, wake func()) error {
	wake()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-b.broken:
			return errors.New("connection lost")
		case <-b.queued:
			wake()
		}
	}
}

func (b *watchedBroker) NextDue(context.Context, []string, []string) (*time.Duration, error) {
	return b.due.Load(), nil
}

func watchedWorker(t *testing.T, b *watchedBroker) (*Worker, *atomic.Int32) {
	w := newTestWorker(t, b)
	w.config.pollInterval = time.Hour
	var runs atomic.Int32
	w.RegisterJobHandler("t", func(context.Context, *job.Job) (json.RawMessage, error) {
		runs.Add(1)
		return nil, nil
	})
	return w, &runs
}

func settle(t *testing.T, b *watchedBroker) {
	t.Helper()
	eventually(t, func() bool { return b.claims.Load() > 0 }, "looks once at the start")
	time.Sleep(30 * time.Millisecond)
}

func TestIdleWorkerRunsAJobWhenItIsQueued(t *testing.T) {
	b := newWatchedBroker()
	w, runs := watchedWorker(t, b)
	defer run(t, w)()
	settle(t, b)
	before := b.claims.Load()
	time.Sleep(50 * time.Millisecond)
	require.Equal(t, before, b.claims.Load(), "an idle worker doesn't keep asking")

	enqueue(t, b, 1)
	b.queued <- struct{}{}
	eventually(t, func() bool { return runs.Load() == 1 }, "the job runs")
}

func TestIdleWorkerWakesForADelayedJob(t *testing.T) {
	b := newWatchedBroker()
	b.due.Store(new(150 * time.Millisecond))
	w, runs := watchedWorker(t, b)
	defer run(t, w)()
	settle(t, b)
	enqueue(t, b, 1) // nobody rings
	eventually(t, func() bool { return runs.Load() == 1 }, "the job runs when due")
}

func TestWorkerLooksForJobsWhileItIsNotTold(t *testing.T) {
	b := newWatchedBroker()
	w, runs := watchedWorker(t, b)
	w.config.pollInterval = 20 * time.Millisecond
	defer run(t, w)()
	settle(t, b)
	b.broken <- struct{}{}
	enqueue(t, b, 1)
	eventually(t, func() bool { return runs.Load() == 1 }, "the job is found without a wake-up")
}
