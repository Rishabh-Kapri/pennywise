package worker

import (
	"context"
	"encoding/json"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// messageExtract handles model.JobTypeMessageExtract. It pulls the account,
// merchant, amount and date out of the message text.
//
// Transactions continue to message.verify. Bills and refunds go to the API.
func messageExtract(deps MessageDeps) jobrunner.HandlerFunc {
	messageIn := func(p *model.MessageExtractPayload) *model.ReceivedMessage { return &p.Message }
	return messageStep(deps, messageIn, messageJob.extract)
}

func (m messageJob) extract(ctx context.Context, p model.MessageExtractPayload) (json.RawMessage, error) {
	jobrunner.ReportProgress(ctx, job.Progress{Message: "Reading the details"})
	extractor, err := m.Pipeline.Extract(ctx, m.budgetID)
	if err != nil {
		err = errs.Wrap(errs.CodeMessageExtractFailed, "pick extract adapter", err)
		return m.failed(ctx, pipeline.StepExtract, err, nil)
	}
	modelCtx := llmusage.WithPurpose(ctx, model.LLMPurposePipelineExtract)
	// Continuing a contradictory check in Review confirms a transaction.
	if !p.Verdict.IsTransaction && asksForPayment(p.Verdict.MessageType) {
		bill, err := extractor.ExtractBill(modelCtx, toPortMessage(p.Message))
		if err != nil {
			return m.failed(ctx, pipeline.StepExtract, errs.Wrap(errs.CodeMessageExtractFailed, "read bill", err), nil)
		}
		bill, ok := textBill(p.Verdict.MessageType, p.Message, bill)
		if !ok {
			return m.finish(ctx, model.MessageOutcomeNotTransaction, "a bill without a clear amount and due date", bill)
		}
		return m.saveBill(ctx, bill)
	}
	if !p.Verdict.IsTransaction && p.Verdict.MessageType == model.RefundMessageType {
		read, err := extractor.ExtractRefund(modelCtx, toPortMessage(p.Message))
		if err != nil {
			return m.failed(ctx, pipeline.StepExtract, errs.Wrap(errs.CodeMessageExtractFailed, "read refund", err), nil)
		}
		return m.saveRefund(ctx, read)
	}
	entities, err := extractor.Extract(modelCtx, toPortMessage(p.Message))
	if err != nil {
		return m.failed(ctx, pipeline.StepExtract, errs.Wrap(errs.CodeMessageExtractFailed, "extract entities", err), nil)
	}

	return m.sendEntities(ctx, model.MessageEntitiesPayload{
		Message:  p.Message,
		Verdict:  p.Verdict,
		Entities: toModelEntities(entities),
	}, entities, pipeline.StepVerify, pipeline.StepLookup, pipeline.StepPredict)
}
