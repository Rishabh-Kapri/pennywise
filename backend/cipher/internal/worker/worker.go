// Package worker runs cipher's jobs. Like internal/handler (HTTP) it is an
// inbound adapter: it turns a claimed job into calls on the ports and queues
// the next step. The decisions live in the adapters behind the ports.
package worker

import (
	"context"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/otelSDK"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// WorkerDeps is what the worker and its handlers run with.
type WorkerDeps struct {
	Queues     []string
	Broker     job.Broker
	Messages   MessageDeps
	Statements StatementDeps
	Receipts   ReceiptDeps
	Bills      BillDeps
	Merchants  MerchantMemory

	// AgentRuns records an agent run for each job of a step that calls
	// models (withAgentRun). Nil: no runs are recorded.
	AgentRuns AgentRuns
	// Telemetry traces those jobs (withTrace). Nil: their calls stand alone.
	Telemetry otelSDK.TelemetryProvider

	// Jobs finds the next jobs an earlier attempt of a step already queued
	// (withEarlierChoice). Nil: a retried step decides again.
	Jobs ChildJobs
}

// ChildJobs is the part of the job store the worker reads.
type ChildJobs interface {
	ListChildren(ctx context.Context, rootID, parentID uuid.UUID) ([]job.Job, error)
}

// Setup builds cipher's worker on the broker main already opened, registers
// its handlers and runs it until ctx is cancelled and in-flight jobs finish.
// With no broker (JOB_DRIVER unset) nothing starts and it returns nil.
func Setup(ctx context.Context, deps WorkerDeps) error {
	if deps.Broker == nil {
		logger.Logger(ctx).Info("job worker off (JOB_DRIVER not set)")
		return nil
	}

	w, err := jobrunner.NewWorker(
		deps.Broker,
		jobrunner.WithConcurrency(3),
		jobrunner.WithQueues(deps.Queues),
		jobrunner.WithPrefix("cipher"),
	)
	if err != nil {
		return errs.Wrap(errs.CodeWorkerCreateError, "create job worker failed", err)
	}

	// Message steps keep the path an earlier attempt chose: asking the model
	// again could pick a different one and run both.
	modelStep := func(h jobrunner.HandlerFunc) jobrunner.HandlerFunc {
		return withEarlierChoice(deps.Jobs, withAgentRun(deps.AgentRuns, withTrace(deps.Telemetry, h)))
	}
	w.RegisterJobHandler(sharedModel.JobTypeMessageReceived, modelStep(messageReceived(deps.Messages)))
	w.RegisterJobHandler(sharedModel.JobTypeMessageExtract, modelStep(messageExtract(deps.Messages)))
	w.RegisterJobHandler(sharedModel.JobTypeMessageVerify, modelStep(messageVerify(deps.Messages)))
	w.RegisterJobHandler(sharedModel.JobTypeMessageLookup, withEarlierChoice(deps.Jobs, withTrace(deps.Telemetry, messageLookup(deps.Messages))))
	w.RegisterJobHandler(sharedModel.JobTypeMessagePredict, modelStep(messagePredict(deps.Messages)))
	w.RegisterJobHandler(sharedModel.JobTypeStatementExtract, withAgentRun(deps.AgentRuns, withTrace(deps.Telemetry, statementExtract(deps.Statements))))
	w.RegisterJobHandler(sharedModel.JobTypeBillRead, modelStep(billRead(deps.Messages, deps.Bills)))
	w.RegisterJobHandler(sharedModel.JobTypeReceiptEmail, modelStep(receiptEmail(deps.Messages, deps.Receipts, deps.Bills)))
	w.RegisterJobHandler(sharedModel.JobTypeReceiptRead, withAgentRun(deps.AgentRuns, withTrace(deps.Telemetry, receiptRead(deps.Receipts))))

	w.RegisterJobHandler(sharedModel.JobTypeReceiptRemember, withTrace(deps.Telemetry, receiptRemember(deps.Receipts)))
	w.RegisterJobHandler(sharedModel.JobTypePaymentRemember, withTrace(deps.Telemetry, paymentRemember(deps.Merchants)))

	if err := w.Run(ctx); err != nil {
		return errs.Wrap(errs.CodeWorkerRunError, "worker run failed", err)
	}
	return nil
}
