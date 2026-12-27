// Package worker runs cipher's jobs. Like internal/handler (HTTP) it is an
// inbound adapter: it turns a claimed job into calls on the ports and queues
// the next step. The decisions live in the adapters behind the ports.
package worker

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/factory"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

// WorkerDeps are the ports the handlers call.
type WorkerDeps struct {
	Queues []string
	Broker job.Broker
	// Pipeline picks a step's adapter for each budget.
	Pipeline factory.MessagePipeline

	// ParkLowConfidence sends low-confidence check and verify answers to a
	// person. Off, they're only logged. Details that don't match always park.
	ParkLowConfidence bool

	// Statement adapter
	StatementImport factory.StatementImportPipeline
	// Receipts reads the receipts attached to a transaction.
	Merchants MerchantMemory
	Receipts  ReceiptDeps
	// Bills reads the PDFs of bill emails.
	Bills BillDeps
	// StatementPasswords are the accounts' saved PDF passwords, opened with
	// SecretBox (LLM_CREDENTIALS_KEY, the key the API sealed them with).
	// Either nil: only a typed password is tried.
	StatementPasswords repository.StatementPasswordRepository
	SecretBox          *utils.SecretBox

	// AgentRuns records an agent run for each job of a step that calls
	// models (withAgentRun). Nil: no runs are recorded.
	AgentRuns AgentRuns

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
	w.RegisterJobHandler(sharedModel.JobTypeMessageReceived,
		withEarlierChoice(deps, withAgentRun(deps, messageReceived(deps))))
	w.RegisterJobHandler(sharedModel.JobTypeMessageExtract,
		withEarlierChoice(deps, withAgentRun(deps, messageExtract(deps))))
	w.RegisterJobHandler(sharedModel.JobTypeMessageVerify,
		withEarlierChoice(deps, withAgentRun(deps, messageVerify(deps))))
	w.RegisterJobHandler(sharedModel.JobTypeMessageLookup, withEarlierChoice(deps, messageLookup(deps)))
	w.RegisterJobHandler(sharedModel.JobTypeMessagePredict,
		withEarlierChoice(deps, withAgentRun(deps, messagePredict(deps))))
	w.RegisterJobHandler(sharedModel.JobTypeStatementExtract, withAgentRun(deps, statementExtract(deps)))

	w.RegisterJobHandler(sharedModel.JobTypeBillRead, withEarlierChoice(deps, withAgentRun(deps, billRead(deps))))
	w.RegisterJobHandler(sharedModel.JobTypeReceiptRead, withAgentRun(deps, receiptRead(deps.Receipts)))

	w.RegisterJobHandler(sharedModel.JobTypeReceiptRemember, receiptRemember(deps.Receipts))
	w.RegisterJobHandler(sharedModel.JobTypePaymentRemember, paymentRemember(deps.Merchants))

	if err := w.Run(ctx); err != nil {
		return errs.Wrap(errs.CodeWorkerRunError, "worker run failed", err)
	}
	return nil
}
