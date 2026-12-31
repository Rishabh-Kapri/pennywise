package main

import (
	"context"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/websocket"
	jobWorker "github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/worker"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
)

// startListeners passes on what other services publish to websocket clients.
func (a *app) startListeners(ctx context.Context) {
	if !a.config.PrivatePreview {
		go websocket.NewRedisStreamListener(a.redis, a.hub).Listen(ctx)
	}
	if a.jobs.Updates != nil {
		forwarder := &service.JobUpdateForwarder{
			Source:      a.jobs.Updates,
			Websocket:   a.websocket,
			Store:       a.jobs.Store,
			Connections: a.db.MailConnection,
		}
		go forwarder.Run(ctx)
	}
}

// runScheduler books due recurring transactions every hour. Materialization is
// driven by each rule's next_date, so a missed tick (or a restart) is caught up
// on the following pass.
func (a *app) runScheduler(ctx context.Context) {
	if a.config.PrivatePreview {
		return
	}
	// let the server finish coming up before the first pass
	select {
	case <-time.After(30 * time.Second):
		a.runRecurring(ctx)
	case <-ctx.Done():
		return
	}

	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			a.runRecurring(ctx)
		case <-ctx.Done():
			return
		}
	}
}

func (a *app) runRecurring(ctx context.Context) {
	a.userRemoval.CleanFiles(ctx)
	result, err := a.recurring.RunDueAllBudgets(ctx)
	if err != nil {
		logger.Logger(ctx).Error("recurring transactions run failed", "error", err)
		return
	}
	if err := a.bills.Refresh(ctx, nil); err != nil {
		logger.Logger(ctx).Error("bills refresh failed", "error", err)
	}
	if err := a.emailedReceipts.MatchAll(ctx); err != nil {
		logger.Logger(ctx).Error("matching emailed receipts failed", "error", err)
	}
	if err := a.alerts.RefreshAll(ctx); err != nil {
		logger.Logger(ctx).Error("reminders refresh failed", "error", err)
	}
	if result.Created > 0 || result.Skipped > 0 {
		logger.Logger(ctx).Info(
			"recurring transactions run complete",
			"created", result.Created,
			"skipped", result.Skipped,
		)
	}
}

// startWorker runs the message pipeline's last steps as jobs. Off without a job
// queue. done closes once in-flight jobs finish after ctx is cancelled.
func (a *app) startWorker(ctx context.Context) (failed <-chan error, done <-chan struct{}) {
	workerErr := make(chan error, 1)
	workerDone := make(chan struct{})
	deps := jobWorker.Deps{
		Queues:              a.config.JobQueues,
		Broker:              a.jobs.Broker,
		Messages:            a.newMessageJobs(),
		StatementUploads:    a.statements.Uploads,
		StatementExtraction: a.statements.Extraction,
		Expected:            a.expected,
		Bills:               a.bills,
		Receipts:            a.receipts.Matching,
		Emailed:             a.emailedReceipts,
		Cleanup:             a.jobServices.Cleanup,
	}
	go func() {
		defer close(workerDone)
		if err := jobWorker.Setup(ctx, deps); err != nil {
			workerErr <- err
		}
	}()
	return workerErr, workerDone
}
