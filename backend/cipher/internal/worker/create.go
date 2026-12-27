package worker

import (
	"context"
	"encoding/json"
	"math"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
)

// createTransaction hands a predicted message to go-pennywise-api.
func (m messageJob) createTransaction(
	ctx context.Context,
	p model.MessageEntitiesPayload,
	res ports.PredictionResult,
	source model.MessagePredictionSource,
	output any,
) (json.RawMessage, error) {
	why := missingDetails(p.Verdict, p.Entities)
	if why == "" {
		why = messageMismatch(p.Message, p.Entities)
	}
	if why != "" {
		// Verify catches these when it runs; with it off they'd be booked.
		return m.park(ctx, why, model.MessageReview{
			Step: string(pipeline.StepVerify), Reason: model.ReviewReasonUnverified,
			Entities: &p.Entities, Unsure: verifiedFields,
			Draft: draftOf(p, toModelPrediction(res, source)),
		}, output)
	}
	return m.enqueue(ctx, model.JobTypeTransactionCreate, model.QueuePennywise,
		createPayload(p, toModelPrediction(res, source)), "", output)
}

// missingDetails says what a transaction can't be made without, blank when
// the amount, date and direction were read. Without a direction the API would
// take the extracted amount's sign, and a debit read as positive would be
// booked as money in.
func missingDetails(v model.MessageVerdict, e model.MessageEntities) string {
	switch {
	case v.Type != string(ports.DebitTransactionType) && v.Type != string(ports.CreditTransactionType):
		return "Couldn't tell whether money went out or came in, so check the amount."
	case e.Amount == 0 || math.IsNaN(e.Amount) || math.IsInf(e.Amount, 0):
		return "No amount could be read from this message, so enter it."
	case e.Date.IsZero():
		return "No date could be read from this message, so enter it."
	}
	return ""
}

// createPayload is the transaction.create payload for p with prediction.
func createPayload(p model.MessageEntitiesPayload, prediction model.MessagePrediction) model.TransactionCreatePayload {
	return model.TransactionCreatePayload{
		Message:     p.Message,
		Verdict:     p.Verdict,
		Entities:    p.Entities,
		Prediction:  prediction,
		Source:      messageSource(p.Message, p.Entities, p.Verdict),
		DisplayText: displayText(p.Message),
	}
}

// draftOf is the transaction p would make, for a person to finish. Without an
// amount nothing was read that a transaction could be made from.
func draftOf(p model.MessageEntitiesPayload, prediction model.MessagePrediction) *model.TransactionCreatePayload {
	if p.Entities.Amount == 0 {
		return nil
	}
	draft := createPayload(p, prediction)
	return &draft
}
