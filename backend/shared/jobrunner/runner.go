// This package gives a unified methods to run the jobs in the services
package jobrunner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"math/rand"
	"os"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	jobPort "github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// A job's outcome is written with its own context and timeout, so shutting
// the worker down doesn't leave a finished job marked running.
const persistTimeout = 10 * time.Second

type HandlerFunc func(ctx context.Context, job *jobPort.Job) (json.RawMessage, error)

type workerOpts struct {
	concurrency       int
	prefix            string
	heartbeatInterval time.Duration
	reaperInterval    time.Duration
	staleThreshold    time.Duration
	shutdownTimeout   time.Duration
	pollInterval      time.Duration // wait after finding no job ready
	baseBackoff       time.Duration
	maxBackoff        time.Duration
	queues            []string
}
type workerOpt func(*workerOpts)

type jobRegistry struct {
	handlers map[string]HandlerFunc
}

type Worker struct {
	broker   jobPort.Broker
	registry jobRegistry
	config   workerOpts
	wg       sync.WaitGroup
}

func defaultWorkerOpts() workerOpts {
	return workerOpts{
		concurrency:       5,
		heartbeatInterval: 30 * time.Second,
		reaperInterval:    30 * time.Second,
		staleThreshold:    5 * time.Minute,
		prefix:            "pw",
		shutdownTimeout:   time.Second * 30,
		pollInterval:      time.Second * 10,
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

// Returns a new worker that will run the job
func NewWorker(broker jobPort.Broker, opts ...workerOpt) (*Worker, error) {
	workerOpts := defaultWorkerOpts()
	for _, opt := range opts {
		opt(&workerOpts)
	}
	if len(workerOpts.queues) == 0 {
		return nil, errs.New(errs.CodeJobInvalidOption, "worker needs a queue (jobrunner.WithQueues)")
	}
	logger.Logger(context.Background()).Info("opts", "queues", workerOpts.queues,
		"prefix", workerOpts.prefix, "concurrency", workerOpts.concurrency)
	return &Worker{
		broker:   broker,
		registry: jobRegistry{handlers: map[string]HandlerFunc{}},
		config:   workerOpts,
		wg:       sync.WaitGroup{},
	}, nil
}

// overrides an existing handler for a jobType
func (w *Worker) RegisterJobHandler(jobType string, h HandlerFunc) {
	w.registry.handlers[jobType] = h
}

// Run claims and runs jobs until ctx is cancelled.
//
// On shutdown the worker stops claiming at once, and running jobs get
// shutdownTimeout to finish. Jobs still running then are cancelled and handed
// back to the queue without using up their attempt (ReleaseClaim).
func (w *Worker) Run(ctx context.Context) error {
	if len(w.registry.handlers) == 0 {
		return errs.New(errs.CodeJobInvalidOption, "worker has no job handlers")
	}
	// Handlers run on their own context, not ctx: shutdown must not cancel
	// a job that can still finish in the grace period.
	jobsCtx, stopJobs := context.WithCancel(context.WithoutCancel(ctx))
	defer stopJobs()
	w.poolStart(ctx, jobsCtx)

	<-ctx.Done()

	waitCtx, cancel := context.WithTimeout(context.Background(), w.config.shutdownTimeout)
	defer cancel()
	if err := w.poolWait(waitCtx); err == nil {
		return nil
	}
	logger.Logger(ctx).Warn("shutdown timeout reached, stopping running jobs")
	stopJobs()
	releaseCtx, cancelRelease := context.WithTimeout(context.Background(), persistTimeout)
	defer cancelRelease()
	return w.poolWait(releaseCtx)
}

// handlerTypes lists the job types this worker can run, for ClaimJob.
func (w *Worker) handlerTypes() []string {
	return slices.Sorted(maps.Keys(w.registry.handlers))
}

func instanceID() string {
	host, err := os.Hostname()
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%s-%d", host, os.Getpid())
}

// handler panic in handler code
func (w *Worker) runJobHandler(
	ctx context.Context,
	job *jobPort.Job,
	handler HandlerFunc,
) (result json.RawMessage, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errs.New(errs.CodeJobHandlerError, "handler panicked: %v", r)
			logger.Logger(ctx).Error("handler panicked", "panic", r, "stack", string(debug.Stack()))
		}
	}()
	ctx = job.Metadata.Context(ctx)
	return handler(ctx, job)
}

func (w *Worker) handleFailure(ctx context.Context, job *jobPort.Job, claim jobPort.Claim, jobErr error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), persistTimeout)
	defer cancel()

	var err error
	var later *laterError
	if errors.As(jobErr, &later) {
		err = w.broker.Postpone(ctx, claim, jobErr.Error(), time.Now().Add(later.after))
	} else if job.Attempt >= job.MaxAttempts {
		err = w.broker.MarkDead(ctx, claim, jobErr.Error(), "all attempts exhausted")
	} else {
		backoff := w.computeBackoff(job.Attempt)
		nextRunAt := time.Now().Add(backoff)
		err = w.broker.MarkPending(ctx, job, claim, jobErr.Error(), nextRunAt)
	}
	if errs.HasCode(err, errs.CodeJobClaimLost) {
		logger.Logger(ctx).Warn("lost job claim before persisting failure attempt", "claim", claim)
		return nil
	}
	return err
}

// startHeartbeat keeps the claim alive until the returned stop func is called.
// It calls onLost when the broker says the claim is lost, and also when no
// heartbeat has got through for half the reaper's threshold: by then the
// reaper may be about to hand the job to another worker, and two copies of
// one job must not run at once.
func (w *Worker) startHeartbeat(heartbeatCtx context.Context, claim jobPort.Claim, onLost func()) func() {
	heartbeatCtx, cancel := context.WithCancel(heartbeatCtx)
	maxSilence := w.config.staleThreshold / 2

	go func() {
		ticker := time.NewTicker(w.config.heartbeatInterval)
		defer ticker.Stop()
		lastOK := time.Now()

		for {
			select {
			case <-heartbeatCtx.Done():
				return
			case <-ticker.C:
				// A hung call must not outlast the next tick.
				beatCtx, beatCancel := context.WithTimeout(heartbeatCtx, w.config.heartbeatInterval)
				err := w.broker.Heartbeat(beatCtx, claim)
				beatCancel()
				if err == nil {
					lastOK = time.Now()
					continue
				}
				if heartbeatCtx.Err() != nil {
					return
				}
				if errs.HasCode(err, errs.CodeJobClaimLost) {
					logger.Logger(heartbeatCtx).Warn("lost claim of job before heartbeat")
					onLost()
					return
				}
				if time.Since(lastOK) >= maxSilence {
					logger.Logger(heartbeatCtx).Error("no heartbeat got through, stopping the job",
						"since_last_ok_s", time.Since(lastOK).Seconds(), "err", err)
					onLost()
					return
				}
				logger.Logger(heartbeatCtx).Warn("heartbeat failed, retrying on next tick", "err", err)
			}
		}
	}()

	return cancel
}

func (w *Worker) execute(ctx context.Context, workerID string, job *jobPort.Job) error {
	handler, ok := w.registry.handlers[job.Type]
	claim := jobPort.Claim{
		JobID:    job.ID,
		WorkerID: workerID,
		Attempt:  job.Attempt,
		BudgetID: job.BudgetID,
		Type:     job.Type,
	}
	if !ok {
		logger.Logger(ctx).Warn("no handler registered for job", "type", job.Type)
		persistCtx, persistCancel := context.WithTimeout(context.Background(), persistTimeout)
		defer persistCancel()
		err := w.broker.MarkDead(
			persistCtx,
			claim,
			fmt.Sprintf("no handler registered for type: %q", job.Type),
			"no handler registered",
		)
		if err != nil && !errs.HasCode(err, errs.CodeJobClaimLost) {
			return err
		}
		return nil
	}

	// A lost claim means another worker may own the job now: stop the handler.
	handlerCtx, cancelHandler := context.WithCancel(ctx)
	defer cancelHandler()
	stopHeartbeat := w.startHeartbeat(handlerCtx, claim, cancelHandler)
	defer stopHeartbeat()

	jobStartTime := time.Now()
	result, err := w.runJobHandler(withProgress(handlerCtx, w.broker, claim), job, handler)
	if err != nil && ctx.Err() != nil {
		// Shutdown stopped the job; it didn't fail. Hand it back with its
		// attempt so a deploy doesn't use up retries.
		return w.releaseClaim(ctx, claim)
	}
	if err != nil {
		return w.handleFailure(ctx, job, claim, err)
	}

	duration := time.Since(jobStartTime)

	persistCtx, persistCancel := context.WithTimeout(context.Background(), persistTimeout)
	defer persistCancel()
	if err = w.broker.MarkCompleted(persistCtx, claim, result, duration); err != nil {
		if errs.HasCode(err, errs.CodeJobClaimLost) {
			logger.Logger(ctx).Warn("lost task ownership before MarkCompleted")
			return nil
		}
		return errs.Wrap(errs.CodeJobUpdateFailed, "error while marking job complete", err)
	}
	logger.Logger(ctx).Info("job completed", "duration_s", duration.Seconds())
	return nil
}

func (w *Worker) releaseClaim(ctx context.Context, claim jobPort.Claim) error {
	persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), persistTimeout)
	defer cancel()
	err := w.broker.ReleaseClaim(persistCtx, claim, "stopped by worker shutdown")
	if err == nil || errs.HasCode(err, errs.CodeJobClaimLost) {
		logger.Logger(ctx).Info("job handed back on shutdown", "job_id", claim.JobID)
		return nil
	}
	return err
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// poolStart starts the claim loops and the reaper on ctx, and runs each
// claimed job on jobsCtx.
func (w *Worker) poolStart(ctx, jobsCtx context.Context) {
	types := w.handlerTypes()
	log := logger.Logger(ctx)
	log.Info(
		"starting worker pool",
		"queue",
		w.config.queues,
		"concurrency",
		w.config.concurrency,
		"prefix",
		w.config.prefix,
	)

	for i := 0; i < w.config.concurrency; i++ {
		workerID := fmt.Sprintf("%s-%s-%d", w.config.prefix, instanceID(), i+1)
		log.Info("worker", "id", workerID)
		w.wg.Go(func() {
			for {
				if ctx.Err() != nil { // shutting down: claim nothing new
					return
				}
				// Release and manual retry can reuse an attempt number on this
				// same worker. Fence late writes from its previous delivery.
				owner := workerID + "-" + uuid.NewString()
				job, err := w.broker.ClaimJob(ctx, w.config.queues, types, owner)
				if err == nil {
					log.Info("got a job", "job_id", job.ID, "type", job.Type, "attempt", job.Attempt, "worker", workerID)
					if jobErr := w.execute(jobsCtx, owner, job); jobErr != nil {
						log.Error("execute job failed", "err", jobErr)
					}
					continue
				}
				if ctx.Err() != nil {
					return
				}
				if errs.HasCode(err, errs.CodeJobsUnavailable) {
					sleep(ctx, w.config.pollInterval)
					continue
				}
				log.Error("claim failed, will retry", "err", err)
				backoff := w.computeBackoff(3)
				sleep(ctx, backoff)
				continue
			}
		})
	}

	reaperID := fmt.Sprintf("%s-reaper", w.config.prefix)
	w.wg.Go(func() {
		newReaper(
			reaperID,
			w.broker,
			w.config.reaperInterval,
			w.config.staleThreshold,
		).start(ctx)
	})
}

func (w *Worker) poolWait(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.wg.Wait()
	}()

	select {
	case <-ctx.Done(): // timeout reached
		return ctx.Err()
	case <-done: // all workers finished
		return nil
	}
}

func (w *Worker) computeBackoff(attempts int) time.Duration {
	base := float64(w.config.baseBackoff)
	ceiling := float64(w.config.maxBackoff)
	attempt := float64(max(attempts-1, 0))

	exp := math.Min(ceiling, base*math.Pow(2, attempt))
	// used to prevent all workers retyring at the exact same time
	jitter := rand.Float64() * exp
	backoff := time.Duration(jitter)
	return backoff
}
