package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/ingest/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// Counts is what queuing a batch of messages did.
type Counts struct {
	Queued     int `json:"queued"`     // new message.received jobs
	Duplicates int `json:"duplicates"` // already queued earlier
	Dropped    int `json:"dropped"`    // messages that can never be queued (e.g. empty body)
}

func (c *Counts) add(o Counts) {
	c.Queued += o.Queued
	c.Duplicates += o.Duplicates
	c.Dropped += o.Dropped
}

// queueAll accepts each message for budgets, reporting progress as it goes.
// A message that can never be queued is dropped, so it can't block the rest;
// any other failure stops the batch for a retry.
func queueAll(
	ctx context.Context,
	ingest IngestService,
	budgets []uuid.UUID,
	messages []ports.InboundMessage,
	opts []job.EnqueueOption,
) (Counts, error) {
	var counts Counts
	for i, msg := range messages {
		jobrunner.ReportProgress(ctx, job.Progress{Message: "Queuing emails", Current: i + 1, Total: len(messages)})
		accepted, err := ingest.Accept(ctx, budgets, msg, opts...)
		if errs.HasCode(err, errs.CodeIngestInvalidMessage) {
			logger.Logger(ctx).Warn("dropping message that can't be queued", "external_id", msg.ExternalID, "err", err)
			counts.Dropped++
			continue
		}
		if err != nil {
			return counts, err
		}
		for _, q := range accepted.Jobs {
			if q.Duplicate {
				counts.Duplicates++
			} else {
				counts.Queued++
			}
		}
	}
	return counts, nil
}
