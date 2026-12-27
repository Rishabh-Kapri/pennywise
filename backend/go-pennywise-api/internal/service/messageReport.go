package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// MessageReports saves how each message's run ended.
type MessageReports struct {
	messages repository.InboundMessageRepository
}

// RecordReport saves how a message's run ended, from its pipeline.report job:
// the message's first report creates its inbound_messages row, a later one
// moves it out of processing. Only the current report may queue learning.
//
// A report the row refuses (it
// wasn't waiting on a run) is logged, not retried: the row is right and the
// report is kept on its job.
func (s *MessageReports) RecordReport(
	ctx context.Context,
	reportJobID uuid.UUID,
	reportedAt time.Time,
	p model.PipelineReportPayload,
) (bool, error) {
	if s.messages == nil {
		return true, nil
	}
	key := p.Message.Key(utils.MustBudgetID(ctx))
	wrote, err := s.messages.RecordReport(ctx, model.InboundMessageReport{
		SMSOrigin: p.Message.SMSOrigin, MailAccount: p.Message.MailAccount,
		Key:            key,
		Outcome:        p.Outcome,
		Reason:         p.Reason,
		Review:         p.Review,
		TransactionIDs: p.TransactionIDs,
		ReportJobID:    reportJobID,
		ReportedAt:     reportedAt,
	})
	if err != nil {
		return false, errs.Wrap(errs.CodePipelineReportFailed, "record message outcome", err)
	}
	if wrote {
		return true, nil
	}
	row, err := s.messages.Get(ctx, key)
	if err != nil {
		return false, errs.Wrap(errs.CodePipelineReportFailed, "read message outcome", err)
	}
	if row.ReportJobID != reportJobID {
		logger.Logger(ctx).Warn("a run reported for a message that wasn't waiting on one",
			"status", row.Status, "outcome", p.Outcome, "reportJobId", reportJobID)
		return false, nil
	}
	return row.Status == model.InboundMessageDone, nil
}
