package jobrunner

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	jobPort "github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// minIdle keeps a due job that can't be claimed right now (another worker is
// claiming it) from being asked for in a tight loop.
const minIdle = 100 * time.Millisecond

// doorbell wakes every idle worker at once. Take wait() before looking for a
// job: a ring after that is never missed.
type doorbell struct {
	mu        sync.Mutex
	rung      chan struct{}
	listening bool // the broker says when a job is queued
}

func (d *doorbell) wait() <-chan struct{} {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.rung == nil {
		d.rung = make(chan struct{})
	}
	return d.rung
}

func (d *doorbell) ring(listening bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.listening = listening
	if d.rung != nil {
		close(d.rung)
		d.rung = nil
	}
}

func (d *doorbell) isListening() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.listening
}

// watch rings the bell whenever the broker says a job was queued, and connects
// again when that breaks. Workers look every pollInterval while it's down.
func (w *Worker) watch(ctx context.Context) {
	watcher, ok := w.broker.(jobPort.Watcher)
	if !ok {
		return
	}
	for ctx.Err() == nil {
		err := watcher.Watch(ctx, w.config.queues, func() { w.bell.ring(true) })
		w.bell.ring(false)
		if ctx.Err() != nil || errors.Is(err, jobPort.ErrCannotWatch) {
			return
		}
		logger.Logger(ctx).Warn("not told about new jobs, looking for them until reconnected", "err", err)
		sleep(ctx, w.config.pollInterval)
	}
}

// idle waits until there may be a job to claim: one was queued, a delayed one
// is due, or it has been long enough to look anyway.
func (w *Worker) idle(ctx context.Context, types []string, rung <-chan struct{}) {
	wait := w.config.pollInterval
	if watcher, ok := w.broker.(jobPort.Watcher); ok && w.bell.isListening() {
		if due, err := watcher.NextDue(ctx, w.config.queues, types); err == nil {
			wait = w.config.maxIdle
			if due != nil {
				wait = min(wait, max(*due, minIdle))
			}
		}
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-rung:
	case <-timer.C:
	}
}
