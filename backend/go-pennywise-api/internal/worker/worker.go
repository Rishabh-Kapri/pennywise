// Package worker runs go-pennywise-api's jobs. Like internal/handler (HTTP) it
// is an inbound adapter: it turns a claimed job into a service call. These are
// the last steps of the message pipeline; the rest run in cipher.
package worker

import (
	"context"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/google/uuid"
)

type messageJobs interface {
	CreateTransaction(ctx context.Context, p model.TransactionCreatePayload) (model.TransactionCreateResult, error)
	LearnTransaction(ctx context.Context, p model.TransactionLearnPayload) error
	RecordReport(ctx context.Context, reportJobID uuid.UUID, reportedAt time.Time, p model.PipelineReportPayload) (bool, error)
}

// Deps are what the handlers call.
type Deps struct {
	Queues   []string
	Broker   job.Broker
	Messages messageJobs
	// StatementUploads imports the statements ingest fetched from email;
	// StatementExtraction saves what cipher read from any statement.
	StatementUploads    *service.StatementUploads
	StatementExtraction *service.StatementExtraction
	Bills               service.Bills
	Expected            service.ExpectedPayments
	// Receipts settles bills added on their own, once cipher has read them.
	Receipts service.ReceiptMatching
	// Emailed puts the receipts cipher read from email on their payments.
	Emailed service.EmailedReceipts
	Cleanup *service.JobCleanup
}

// Setup builds the worker on the broker main already opened, registers its
// handlers and runs it until ctx is cancelled and in-flight jobs finish. With
// no broker (JOB_DRIVER unset) nothing starts and it returns nil.
func Setup(ctx context.Context, deps Deps) error {
	if deps.Broker == nil {
		logger.Logger(ctx).Info("job worker off (JOB_DRIVER not set)")
		return nil
	}

	w, err := jobrunner.NewWorker(
		deps.Broker,
		jobrunner.WithConcurrency(3),
		jobrunner.WithQueues(deps.Queues),
		jobrunner.WithPrefix("pennywise"),
	)
	if err != nil {
		return errs.Wrap(errs.CodeWorkerCreateError, "create job worker failed", err)
	}

	w.RegisterJobHandler(model.JobTypeTransactionCreate, transactionCreate(deps))
	w.RegisterJobHandler(model.JobTypePipelineReport, pipelineReport(deps))
	w.RegisterJobHandler(model.JobTypeTransactionLearn, transactionLearn(deps))
	w.RegisterJobHandler(model.JobTypeStatementSave, statementSave(deps))
	w.RegisterJobHandler(model.JobTypeBillSave, billSave(deps))
	w.RegisterJobHandler(model.JobTypeRefundSave, refundSave(deps))
	w.RegisterJobHandler(model.JobTypeReceiptSave, receiptSave(deps))
	w.RegisterJobHandler(model.JobTypeReceiptMatch, receiptMatch(deps))
	w.RegisterJobHandler(model.JobTypeStatementImport, statementImport(deps))
	w.RegisterJobHandler(model.JobTypeJobsPrune, jobsPrune(deps))

	if err := w.Run(ctx); err != nil {
		return errs.Wrap(errs.CodeWorkerRunError, "worker run failed", err)
	}
	return nil
}
