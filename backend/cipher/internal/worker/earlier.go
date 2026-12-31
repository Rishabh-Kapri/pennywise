package worker

import (
	"context"
	"encoding/json"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

type routedStatementKey struct{}

// routedStatement reports whether an earlier attempt of this job already
// sent the message down the statement path.
func routedStatement(ctx context.Context) bool {
	on, _ := ctx.Value(routedStatementKey{}).(bool)
	return on
}

// withEarlierChoice keeps the path an earlier attempt of a step chose.
//
// Next jobs are deduped per job type, so a retried step that asks the model
// again and gets a different answer would queue a second path for the same
// message (statement.fetch and then message.extract). Instead, when the job
// already queued a next job, that is the step's answer:
//
//   - A statement.fetch alone: the message was routed as a statement and the
//     report wasn't queued yet. The step finishes that route without asking.
//   - Any other next job: the step is done; it completes pointing at it.
func withEarlierChoice(jobs ChildJobs, h jobrunner.HandlerFunc) jobrunner.HandlerFunc {
	return func(ctx context.Context, j *job.Job) (json.RawMessage, error) {
		if jobs == nil {
			return h(ctx, j)
		}
		root := j.ID
		if j.RootJobID != nil {
			root = *j.RootJobID
		}
		children, err := jobs.ListChildren(ctx, root, j.ID)
		if err != nil {
			return nil, errs.Wrap(errs.CodeJobLookupFailed, "look for an earlier attempt's next job", err)
		}
		statement := false
		for _, c := range children {
			if c.Type == model.JobTypeStatementFetch {
				statement = true
				continue
			}
			if c.Type == model.JobTypeBillSave || c.Type == model.JobTypeRefundSave || c.Type == model.JobTypeReceiptMatch {
				// It was read but its report wasn't queued yet.
				continue
			}
			logger.Logger(ctx).Info("an earlier attempt already queued the next step",
				"next_type", c.Type, "next_job_id", c.ID)
			return jobrunner.EncodeResult(model.MessageStepResult{NextJobType: c.Type, NextJobID: &c.ID})
		}
		if statement {
			ctx = context.WithValue(ctx, routedStatementKey{}, true)
		}
		return h(ctx, j)
	}
}
