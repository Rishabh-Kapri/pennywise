package telemetry

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
)

type jobKey struct{}

// Job is the background job whose trace the model calls under ctx belong to.
type Job struct {
	Name  string
	calls atomic.Int32
}

// WithJob starts a job's trace: model calls under ctx are named after it.
func WithJob(ctx context.Context, name string) (context.Context, *Job) {
	j := &Job{Name: name}
	return context.WithValue(ctx, jobKey{}, j), j
}

// Calls is how many model calls were traced under the job.
func (j *Job) Calls() int { return int(j.calls.Load()) }

// CountCall notes a model call and returns the name of the job it is for, or "".
func CountCall(ctx context.Context) string {
	j, ok := ctx.Value(jobKey{}).(*Job)
	if !ok {
		return ""
	}
	j.calls.Add(1)
	return j.Name
}

// FailureReason says why something failed without the error's own words, which
// may quote what was sent.
func FailureReason(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "timed out"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	}
	var e *errs.Error
	if !errors.As(err, &e) {
		return "failed"
	}
	if status := errs.StatusOf(err); status != 0 {
		return fmt.Sprintf("%s (HTTP %d)", e.Code, status)
	}
	return string(e.Code)
}
