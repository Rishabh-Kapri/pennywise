package jobrunner

import (
	"time"
)

type workerOpts struct {
	concurrency       int
	prefix            string
	heartbeatInterval time.Duration
	reaperInterval    time.Duration
	staleThreshold    time.Duration
	shutdownTimeout   time.Duration
	pollInterval      time.Duration // wait after finding no job ready, when the broker can't say one was queued
	maxIdle           time.Duration // the same when it can: only guards against a wake-up that got lost
	baseBackoff       time.Duration
	maxBackoff        time.Duration
	queues            []string
}

type workerOpt func(*workerOpts)

func defaultWorkerOpts() workerOpts {
	return workerOpts{
		concurrency:       5,
		heartbeatInterval: 30 * time.Second,
		reaperInterval:    30 * time.Second,
		staleThreshold:    5 * time.Minute,
		prefix:            "pw",
		shutdownTimeout:   time.Second * 30,
		pollInterval:      time.Second * 10,
		maxIdle:           time.Minute * 5,
		baseBackoff:       time.Second * 10,
		maxBackoff:        time.Minute * 5,
	}
}

// WithQueues sets the queues the worker claims from (model.Queue*
// constants). Required: a worker only ever sees jobs on its own queues.
func WithQueues(q []string) workerOpt {
	return func(wo *workerOpts) {
		wo.queues = q
	}
}

// WithConcurrency sets the concurrency for handler goroutines. Default: 5
func WithConcurrency(c int) workerOpt {
	return func(wo *workerOpts) {
		wo.concurrency = c
	}
}

// WithPrefix sets the worker prefix. Default: pw (pennywise)
func WithPrefix(p string) workerOpt {
	return func(wo *workerOpts) {
		wo.prefix = p
	}
}
