package worker

import (
	"context"
	"time"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// How long a job waits for the owner's own server, and how often it looks: soon
// at first, for a restart, then every half hour.
const (
	serverWait    = 48 * time.Hour
	firstServerIn = 2 * time.Minute
	lastServerIn  = 30 * time.Minute
)

// waitForServer returns what puts the job back in the queue when err is only
// that the owner's server is off, or nil when it isn't or the job has waited
// long enough.
func waitForServer(ctx context.Context, j *job.Job, err error) error {
	age := time.Since(j.CreatedAt)
	if !errs.HasCode(err, errs.CodeAIModelUnreachable) || ctx.Err() != nil || age >= serverWait {
		return nil
	}
	after := min(max(age/2, firstServerIn), lastServerIn)
	logger.Logger(ctx).Info("the owner's AI server is off, waiting", "age", age, "nextIn", after, "status", errs.StatusOf(err))
	jobrunner.ReportProgress(ctx, job.Progress{Message: "Waiting for your AI server"})
	return jobrunner.Later(errs.New(errs.CodeAIModelUnreachable, "your AI server isn't answering; this runs when it does"), after)
}
