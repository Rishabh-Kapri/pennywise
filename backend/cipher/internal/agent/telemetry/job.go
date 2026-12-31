package telemetry

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
)

type jobKey struct{}

// Job is the background job whose trace the model calls under ctx belong to.
type Job struct {
	Name string
	// details describe the job. Its calls carry them too: they reach Langfuse
	// while it runs, and its own span only when it ends.
	details []attribute.KeyValue

	mu    sync.Mutex
	steps []Step
}

// Step is one model call of a job, as its trace sums it up.
type Step struct {
	Step    string   `json:"step"`
	Model   string   `json:"model"`
	Seconds float64  `json:"seconds"`
	CostUSD *float64 `json:"cost_usd,omitempty"`
	Failed  string   `json:"failed,omitempty"`
	// Input and Output are what was said, when that is recorded. Langfuse's
	// download of a trace drops them from its calls but keeps them here.
	Input  json.RawMessage `json:"input,omitempty"`
	Output json.RawMessage `json:"output,omitempty"`
}

// WithJob starts a job's trace: model calls under ctx are named after it and
// carry details.
func WithJob(ctx context.Context, name string, details ...attribute.KeyValue) (context.Context, *Job) {
	j := &Job{Name: name, details: append(details, attribute.String("langfuse.trace.name", name))}
	return context.WithValue(ctx, jobKey{}, j), j
}

// JobFrom is the job ctx belongs to, or nil.
func JobFrom(ctx context.Context) *Job {
	j, _ := ctx.Value(jobKey{}).(*Job)
	return j
}

func (j *Job) Details() []attribute.KeyValue { return j.details }

// Steps are the calls that ended so far.
func (j *Job) Steps() []Step {
	j.mu.Lock()
	defer j.mu.Unlock()
	return slices.Clone(j.steps)
}

// Call is one model call being traced.
type Call struct {
	trace.Span
	job     *Job
	step    Step
	started time.Time
}

// NewCall traces span as a call made for step under ctx. name is the trace's
// when no job is running.
func NewCall(ctx context.Context, span trace.Span, name, step, model string) *Call {
	c := &Call{Span: span, job: JobFrom(ctx), step: Step{Step: step, Model: model}, started: time.Now()}
	if c.job != nil {
		span.SetAttributes(c.job.details...)
	} else {
		span.SetAttributes(attribute.String("langfuse.trace.name", name))
	}
	return c
}

// Said keeps what the call was sent (or answered) for the job's summary.
func (c *Call) Said(input bool, text string) {
	if !json.Valid([]byte(text)) {
		return
	}
	if input {
		c.step.Input = json.RawMessage(text)
	} else {
		c.step.Output = json.RawMessage(text)
	}
}

// Cost records what the call cost in US dollars, when somebody said.
func (c *Call) Cost(usd *float64) {
	if usd == nil {
		return
	}
	c.step.CostUSD = usd
	if cost, err := json.Marshal(map[string]float64{"total": *usd}); err == nil {
		c.SetAttributes(attribute.Float64("gen_ai.usage.cost", *usd), attribute.String("langfuse.observation.cost_details", string(cost)))
	}
}

// Answered notes the model that answered.
func (c *Call) Answered(model string) { c.step.Model = cmp.Or(model, c.step.Model) }

// Failed notes why the call failed.
func (c *Call) Failed(reason string) {
	c.step.Failed = reason
	c.SetStatus(codes.Error, reason)
}

// Done ends the call.
func (c *Call) Done() {
	c.End()
	if c.job == nil {
		return
	}
	c.step.Seconds = math.Round(time.Since(c.started).Seconds()*10) / 10
	c.job.mu.Lock()
	defer c.job.mu.Unlock()
	c.job.steps = append(c.job.steps, c.step)
}

// Reason is the error itself when text is recorded, else FailureReason.
func Reason(err error, recordText bool) string {
	if recordText {
		return err.Error()
	}
	return FailureReason(err)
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
