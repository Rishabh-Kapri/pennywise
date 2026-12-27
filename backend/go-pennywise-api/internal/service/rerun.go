package service

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// MessageRerun sends messages through the pipeline again from a chosen step.
type MessageRerun struct {
	jobs     budgetJobs
	messages messageStates
	models   repository.UserLLMModelRepository
	// refetchGmail reads a message from Gmail again; nil without ingest.
	refetchGmail GmailRefetch
}

// RerunInput sends messages through again from From (check, extract or
// predict). Adapter and ModelID pick what From runs, for this run only.
type RerunInput struct {
	RefetchGmail bool            `json:"refetchGmail,omitempty"`
	MessageIDs   []uuid.UUID     `json:"messageIds"`
	From         pipeline.StepID `json:"from"`
	Adapter      string          `json:"adapter,omitempty"`
	ModelID      *uuid.UUID      `json:"modelId,omitempty"`
}

// RerunResult says how many were sent and why the others weren't.
type RerunResult struct {
	Queued  int         `json:"queued"`
	Skipped []RerunSkip `json:"skipped"`
}

type RerunSkip struct {
	MessageID uuid.UUID `json:"messageId"`
	Reason    string    `json:"reason"`
}

// maxRerun bounds one rerun request.
const maxRerun = 100

// rerunSteps are the steps a message can be sent through again from.
var rerunSteps = []pipeline.StepID{pipeline.StepCheck, pipeline.StepExtract, pipeline.StepPredict}

// Rerun sends stopped messages through again from a step, optionally with an
// adapter or model picked for that step and run. Messages that can't be are
// skipped with a reason. CodeInvalidArgument for a bad step or pick.
func (s *MessageRerun) Rerun(ctx context.Context, in RerunInput) (RerunResult, error) {
	result := RerunResult{Skipped: []RerunSkip{}}
	if s.jobs.store == nil || !s.messages.canQueue() {
		return result, errs.New(errs.CodeJobInvalidState, "jobs aren't available")
	}
	if in.RefetchGmail {
		if err := requireOwner(ctx); err != nil {
			return result, err
		}
		if in.From != pipeline.StepCheck {
			return result, errs.New(errs.CodeInvalidArgument, "Gmail re-fetch must start at check")
		}
		if s.refetchGmail == nil {
			return result, errs.New(errs.CodeMailNotConfigured, "ingest unavailable")
		}
	}
	if !slices.Contains(rerunSteps, in.From) {
		return result, errs.New(errs.CodeInvalidArgument, "a message can run again from check, extract or predict")
	}
	if len(in.MessageIDs) == 0 || len(in.MessageIDs) > maxRerun {
		return result, errs.New(errs.CodeInvalidArgument, "choose between 1 and %d messages", maxRerun)
	}
	budgetID, err := utils.BudgetIDFromContext(ctx)
	if err != nil {
		return result, err
	}
	choice, err := s.rerunChoice(ctx, budgetID, in)
	if err != nil {
		return result, err
	}

	for _, id := range in.MessageIDs {
		reason, err := s.rerunOne(ctx, budgetID, id, in.From, choice, in.RefetchGmail)
		if err != nil {
			return result, err
		}
		if reason != "" {
			result.Skipped = append(result.Skipped, RerunSkip{MessageID: id, Reason: reason})
			continue
		}
		result.Queued++
	}
	return result, nil
}

// rerunChoice checks a picked adapter or model against the step it's for:
// the adapter must be one of the step's, and the model one of the owner's
// usable models of the kind that adapter runs.
func (s *MessageRerun) rerunChoice(ctx context.Context, budgetID uuid.UUID, in RerunInput) (*model.MessageStepChoice, error) {
	if in.Adapter == "" && in.ModelID == nil {
		return nil, nil
	}
	catalog, err := pipeline.Load()
	if err != nil {
		return nil, err
	}
	p, _ := catalog.Pipeline(pipeline.MessagePipeline)
	step, ok := p.Step(in.From)
	if !ok {
		return nil, errs.New(errs.CodeInvalidArgument, "unknown step %q", in.From)
	}
	// With only a model picked, it runs on the step's default adapter.
	adapterID := cmp.Or(in.Adapter, step.DefaultAdapter)
	adapter, ok := step.Adapter(adapterID)
	if !ok || adapter.Unavailable {
		return nil, errs.New(errs.CodeInvalidArgument, "%s can't use %q", step.Label, adapterID)
	}
	if in.ModelID != nil {
		if !adapter.UsesModel {
			return nil, errs.New(errs.CodeInvalidArgument, "%s uses no model", adapter.Label)
		}
		if s.models == nil {
			return nil, errs.New(errs.CodeJobInvalidState, "review isn't available")
		}
		models, err := s.models.ListUsableForBudget(ctx, budgetID, adapter.ModelKind)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(models, func(m model.UserLLMModel) bool { return m.ID == *in.ModelID }) {
			return nil, errs.New(errs.CodeInvalidArgument, "that model can't run %s", step.Label)
		}
	}
	return &model.MessageStepChoice{Step: string(in.From), Adapter: in.Adapter, ModelID: in.ModelID}, nil
}

// rerunOne sends one message through again from from. A reason comes back
// when this message can't be.
//
// From check it's a new run, like RunAgain: the old jobs are put away. From
// a later step it carries on like Continue, from the job that last ran that
// step (or the step before it), so what earlier steps read is kept.
func (s *MessageRerun) rerunOne(
	ctx context.Context,
	budgetID, messageID uuid.UUID,
	from pipeline.StepID,
	choice *model.MessageStepChoice,
	refetch bool,
) (string, error) {
	row, chain, err := s.messages.reviewed(ctx, budgetID, messageID)
	if errs.HasCode(err, errs.CodeJobNotFound) {
		return "not found", nil
	}
	if err != nil {
		return "", err
	}
	stopped := row.Status == model.InboundMessageNeedsReview ||
		(row.Status == model.InboundMessageDone &&
			(row.Outcome == model.MessageOutcomeNoPrediction || row.Outcome == model.MessageOutcomeUnverified))
	if !stopped {
		return "it isn't waiting for review", nil
	}
	if activeJob(chain) {
		return "it's still in the pipeline", nil
	}
	received := chain[0]
	msg, err := receivedMessage(&received)
	if err != nil {
		return "", err
	}
	if refetch {
		if msg.Source != model.MessageSourceEmail || msg.Provider != "gmail" || msg.MailAccount == "" || msg.ExternalID == "" || msg.Key(budgetID) != row.Key() {
			return "No original Gmail message is linked.", nil
		}
		fresh, err := s.refetchGmail(ctx, msg.MailAccount, msg.ExternalID)
		if err != nil || fresh.Key(budgetID) != row.Key() || fresh.MailAccount != msg.MailAccount || strings.TrimSpace(fresh.Body) == "" {
			return "Couldn't retrieve the original email. Check the Gmail connection and message.", nil
		}
		msg = fresh
	}
	msg.RunID = "rerun:" + row.ReportJobID.String()
	msg.Choice = choice

	jobType, source, payload, err := rerunPayload(chain, from, msg)
	if err != nil {
		return "", err
	}
	if source == nil {
		return "it never reached " + string(from), nil
	}

	if err := s.messages.move(ctx, row, model.InboundMessageProcessing); err != nil {
		if errs.HasCode(err, errs.CodeJobInvalidState) {
			return "it changed; reload and try again", nil
		}
		return "", err
	}
	opts := []job.EnqueueOption{
		job.WithQueue(model.QueueCipher),
		job.WithBudgetID(&budgetID),
		job.WithIdempotencyKey(msg.IdempotencyKey(budgetID)),
	}
	if from == pipeline.StepCheck {
		opts = append(opts, job.WithRootJobID(received.RootJobID), job.WithParentID(received.ParentID))
	} else {
		root := rootID(source)
		opts = append(opts, job.WithRootJobID(&root), job.WithParentID(&source.ID))
	}
	if err := s.messages.queue(ctx, row, jobType, payload, opts...); err != nil {
		return "", err
	}
	if from == pipeline.StepCheck {
		return "", s.jobs.store.Dismiss(ctx, jobIDs(chain))
	}
	if report := jobByID(chain, row.ReportJobID); report != nil {
		return "", s.jobs.store.Dismiss(ctx, []uuid.UUID{report.ID})
	}
	return "", nil
}

// rerunPayload is the job to queue for a rerun from from, and the job its
// payload comes from (nil when the message never got that far).
func rerunPayload(chain []job.Job, from pipeline.StepID, msg model.ReceivedMessage) (string, *job.Job, []byte, error) {
	switch from {
	case pipeline.StepCheck:
		payload, err := json.Marshal(msg)
		return model.JobTypeMessageReceived, &chain[0], payload, err
	case pipeline.StepExtract:
		source := latestOf(chain, model.JobTypeMessageExtract)
		if source == nil {
			return "", nil, nil, nil
		}
		var p model.MessageExtractPayload
		if err := json.Unmarshal(source.Payload, &p); err != nil {
			return "", nil, nil, errs.Wrap(errs.CodeJobInvalidPayload, "decode extract", err)
		}
		p.Message = msg
		payload, err := json.Marshal(p)
		return model.JobTypeMessageExtract, source, payload, err
	default: // predict
		source := latestOf(chain, model.JobTypeMessagePredict, model.JobTypeMessageLookup, model.JobTypeMessageVerify)
		if source == nil {
			return "", nil, nil, nil
		}
		var p model.MessageEntitiesPayload
		if err := json.Unmarshal(source.Payload, &p); err != nil {
			return "", nil, nil, errs.Wrap(errs.CodeJobInvalidPayload, "decode details", err)
		}
		p.Message = msg
		payload, err := json.Marshal(p)
		return model.JobTypeMessagePredict, source, payload, err
	}
}
