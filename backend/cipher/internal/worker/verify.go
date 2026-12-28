package worker

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// messageVerify handles model.JobTypeMessageVerify. It checks the extracted
// fields against the message text, so a bad extraction never becomes a
// transaction with the wrong amount or date.
//
// It also adds what it could read (channel, VPA, ref, a missing account). Valid
// queues message.lookup. Details that don't match, or a match it wasn't sure of,
// park the message for a person.
func messageVerify(deps MessageDeps) jobrunner.HandlerFunc {
	return messageStep(deps, messageInEntities, messageJob.verify)
}

func (m messageJob) verify(ctx context.Context, p model.MessageEntitiesPayload) (json.RawMessage, error) {
	on, err := m.Pipeline.Enabled(ctx, m.budgetID, pipeline.StepVerify)
	if err != nil {
		return nil, err
	}
	if !on {
		return m.sendEntities(ctx, p, turnedOff(pipeline.StepVerify), pipeline.StepLookup, pipeline.StepPredict)
	}

	jobrunner.ReportProgress(ctx, job.Progress{Message: "Checking the details"})
	verifier, err := m.Pipeline.Verify(ctx, m.budgetID)
	if err != nil {
		return m.failed(ctx, pipeline.StepVerify, errs.Wrap(errs.CodeMessageVerifyFailed, "pick verify adapter", err), &p)
	}
	res, err := verifier.Verify(
		llmusage.WithPurpose(ctx, model.LLMPurposePipelineVerify),
		toPortMessage(p.Message),
		toPortEntities(p.Entities),
	)
	if err != nil {
		return m.failed(ctx, pipeline.StepVerify, errs.Wrap(errs.CodeMessageVerifyFailed, "verify entities", err), &p)
	}
	p.Entities.Channel, p.Entities.VPA, p.Entities.Ref = res.Channel, res.VPA, res.Ref
	p.Entities.VerifiedConfidence, p.Entities.VerifiedBy = &res.Confidence, res.Model
	if strings.TrimSpace(p.Entities.Account) == "" {
		p.Entities.Account = res.Account
	}

	if !res.Valid {
		return m.parkVerify(ctx, p, model.ReviewReasonUnverified,
			"The details read from this message don't match it.", res)
	}
	if m.shouldPark(ctx, pipeline.StepVerify, &res.Confidence) {
		return m.parkVerify(ctx, p, model.ReviewReasonUnsure,
			"Not sure the details read from this message are right.", res)
	}
	return m.sendEntities(ctx, p, res, pipeline.StepLookup, pipeline.StepPredict)
}

// verifiedFields are what verify checks. It answers for them as a whole, so
// when it doubts the details, all of them are in question.
var verifiedFields = []string{"amount", "account", "date", "merchant"}

// parkVerify parks a message whose details couldn't be trusted. Without an
// amount, date or account a transaction can't be made from what was read, so
// there's nothing to continue with.
func (m messageJob) parkVerify(
	ctx context.Context,
	p model.MessageEntitiesPayload,
	why model.MessageReviewReason,
	reason string,
	res ports.VerifyResult,
) (json.RawMessage, error) {
	review := model.MessageReview{
		Step: string(pipeline.StepVerify), Reason: why, Confidence: &res.Confidence, Entities: &p.Entities,
		Unsure: verifiedFields, Draft: draftOf(p, model.MessagePrediction{}),
	}
	if p.Entities.Amount != 0 && !p.Entities.Date.IsZero() && strings.TrimSpace(p.Entities.Account) != "" {
		resume, err := m.resumeJob(model.JobTypeMessageLookup, func(msg model.ReceivedMessage) any {
			return model.MessageEntitiesPayload{Message: msg, Verdict: p.Verdict, Entities: p.Entities}
		})
		if err != nil {
			return nil, err
		}
		review.Resume = resume
	}
	return m.park(ctx, reason, review, res)
}
