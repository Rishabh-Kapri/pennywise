package worker

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// statementImport handles model.JobTypeStatementImport, queued by ingest for
// a PDF fetched from a statement email: it creates the import and queues its
// extract, like an upload.
func statementImport(deps Deps) jobrunner.HandlerFunc {
	return jobrunner.ForBudget(func(
		ctx context.Context, _ *job.Job, _ uuid.UUID,
		p model.StatementImportPayload,
	) (any, error) {
		imp, err := deps.StatementUploads.ImportFromEmail(ctx, p)
		if err != nil {
			return nil, err
		}
		return map[string]any{"importId": imp.ID}, nil
	})
}

// billSave handles model.JobTypeBillSave, queued by cipher for a bill it read.
// Repeating it is safe: a notice updates the bill of its period.
func billSave(deps Deps) jobrunner.HandlerFunc {
	return jobrunner.ForBudget(func(
		ctx context.Context, j *job.Job, budgetID uuid.UUID,
		p model.BillSavePayload,
	) (any, error) {
		if m := p.Message; m.ExternalID != "" {
			p.Bill.SourceKey = m.Source + ":" + m.Provider + ":" + m.ExternalID
		}
		id, err := deps.Bills.SaveNotice(ctx, budgetID, p.Bill)
		if err != nil {
			return nil, err
		}
		if err := deps.Bills.SaveFiles(ctx, budgetID, id, p.Bill.SourceKey, p.Message); err != nil {
			if j.Attempt < j.MaxAttempts || ctx.Err() != nil {
				return nil, err
			}
			// The bill matters more than its PDF, which may still be in the mailbox.
			logger.Logger(ctx).Warn("couldn't keep a bill's PDF", "error", err)
		}
		return nil, nil
	})
}

// refundSave records a shop's notice until the user confirms it.
func refundSave(deps Deps) jobrunner.HandlerFunc {
	return jobrunner.ForBudget(func(
		ctx context.Context, j *job.Job, budgetID uuid.UUID,
		p model.RefundSavePayload,
	) (any, error) {
		m, received := p.Message, p.Message.ReceivedAt
		if received.IsZero() {
			received = j.CreatedAt
		}
		p.Refund.SourceKey = m.Source + ":" + m.Provider + ":" + m.ExternalID
		if m.ExternalID == "" {
			p.Refund.SourceKey = "job:" + j.ID.String()
		}
		p.Refund.ReceivedOn = received.Local().Format(time.DateOnly)
		return nil, deps.Expected.SaveNotice(ctx, budgetID, p.Refund)
	})
}

// statementSave handles model.JobTypeStatementSave, queued by cipher's
// statement.extract: it saves the rows onto their import, which turns it
// ready (or failed, when nothing was found). Errors: CodeJobInvalidPayload,
// and whatever StatementExtraction.Save returns.
func statementSave(deps Deps) jobrunner.HandlerFunc {
	return jobrunner.ForBudget(func(
		ctx context.Context, _ *job.Job, _ uuid.UUID,
		p model.StatementSavePayload,
	) (any, error) {
		return nil, deps.StatementExtraction.Save(ctx, p)
	})
}

// receiptSave handles model.JobTypeReceiptSave, queued by cipher for a bill it
// read. The service makes repeating it safe.
func receiptSave(deps Deps) jobrunner.HandlerFunc {
	return jobrunner.ForBudget(func(
		ctx context.Context, _ *job.Job, _ uuid.UUID,
		p model.ReceiptSavePayload,
	) (any, error) {
		return nil, deps.Receipts.Save(ctx, p.UploadID)
	})
}

// receiptMatch handles model.JobTypeReceiptMatch, queued by cipher for a receipt
// it read from an email. The service makes repeating it safe.
func receiptMatch(deps Deps) jobrunner.HandlerFunc {
	return jobrunner.ForBudget(func(
		ctx context.Context, _ *job.Job, _ uuid.UUID,
		p model.ReceiptMatchPayload,
	) (any, error) {
		return nil, deps.Emailed.Save(ctx, p)
	})
}

// jobsPrune handles model.JobTypeJobsPrune. Its result is how many jobs it cleared.
func jobsPrune(deps Deps) jobrunner.HandlerFunc {
	return jobrunner.ForBudget(func(
		ctx context.Context, _ *job.Job, _ uuid.UUID,
		p model.JobsPrune,
	) (any, error) {
		cleared, err := deps.Cleanup.Run(ctx, p.KeepDays)
		if err != nil {
			return nil, err
		}
		return map[string]int{"cleared": cleared}, nil
	})
}
