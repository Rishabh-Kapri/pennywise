package service

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// maxStatementBytes matches the API's upload limit.
const maxStatementBytes = 20 << 20

// StatementService queues the statements attached to emails for import.
type StatementService struct {
	Queue       Enqueuer
	Connections repository.MailConnectionRepository
	Providers   MailProviders
}

// FetchStatement downloads the PDFs of an email cipher called a statement and
// queues a statement.import for budgetID per file. It returns how many were
// queued. A mailbox no longer feeding budgetID queues nothing.
func (s *StatementService) FetchStatement(
	ctx context.Context,
	budgetID uuid.UUID,
	p model.StatementFetchPayload,
	opts ...job.EnqueueOption,
) (int, error) {
	conn, err := s.Connections.GetByAccount(ctx, p.Provider, strings.ToLower(p.MailAccount))
	if errs.HasCode(err, errs.CodeConnectionNotFound) || (err == nil && conn == nil) {
		logger.Logger(ctx).Info("statement email's mailbox is gone", "provider", p.Provider)
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if !slices.Contains(conn.BudgetIDs, budgetID) {
		return 0, nil
	}
	provider, err := s.Providers.For(conn.Provider)
	if err != nil {
		return 0, err
	}

	queued := 0
	occurrences := map[string]int{}
	for i, att := range p.Attachments {
		occurrence := occurrences[att.FileName]
		occurrences[att.FileName]++
		if !att.IsPDF() || att.Size > maxStatementBytes {
			continue
		}
		jobrunner.ReportProgress(
			ctx,
			job.Progress{Message: "Downloading the statement", Current: i + 1, Total: len(p.Attachments)},
		)
		data, err := provider.Attachment(ctx, *conn, p.MessageID, att.FileName, occurrence)
		if err != nil {
			return queued, err
		}
		if len(data) > maxStatementBytes {
			return queued, errs.New(errs.CodeIngestInvalidMessage, "statement exceeds size limit")
		}
		key := fmt.Sprintf("statement:%s:%s:%s:%d", budgetID, conn.Provider, p.MessageID, i)
		payload := model.StatementImportPayload{ImportedBy: conn.ConnectedBy, Key: key, FileName: att.FileName, Data: data}
		enqueueOpts := append([]job.EnqueueOption{
			job.WithQueue(model.QueuePennywise),
			job.WithBudgetID(&budgetID),
			job.WithIdempotencyKey(key),
		}, opts...)
		if _, err := enqueue(ctx, s.Queue, model.JobTypeStatementImport, payload, enqueueOpts...); err != nil {
			return queued, errs.Wrap(errs.CodeJobEnqueueFailed, "queue statement.import", err)
		}
		queued++
	}
	return queued, nil
}
