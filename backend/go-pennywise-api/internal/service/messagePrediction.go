package service

import (
	"encoding/json"
	"strings"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// minLearnConfidence is how sure a prediction must be to become an alias
// before a person has looked at it.
const minLearnConfidence = 0.8

// learnable reports whether a prediction is good enough to learn from on its
// own. Anything else is learned once the user approves or edits it.
func learnable(prediction model.MessagePrediction) bool {
	if model.IsUncategorized(prediction.CategoryName) {
		return false
	}
	return prediction.Source == model.MessagePredictionMemory || prediction.Confidence >= minLearnConfidence
}

func cipherPrediction(
	budgetID uuid.UUID,
	txn *model.Transaction,
	p model.TransactionCreatePayload,
	text string,
	amount float64,
) model.CipherPredictionRecord {
	source := model.PredictionSourceLLM
	if p.Prediction.Source == model.MessagePredictionMemory {
		source = model.PredictionSourceRule
	}
	categoryConfidence := p.Prediction.Confidence * 100
	payeeConfidence := categoryConfidence
	if c := p.Prediction.PayeeConfidence; c != nil {
		payeeConfidence = *c * 100
	}
	// Verify checks the account against the message with the other details.
	var accountConfidence *float64
	if c := p.Entities.VerifiedConfidence; c != nil {
		accountConfidence = new(*c * 100)
	}
	merchant := p.Entities.Merchant
	var reasoning *string
	if r := strings.TrimSpace(p.Prediction.Reasoning); r != "" {
		reasoning = &r
	}
	return model.CipherPredictionRecord{
		BudgetID:            budgetID,
		TransactionID:       txn.ID,
		EmailText:           &text,
		LLMReasoning:        reasoning,
		Metadata:            predictionTrail(p),
		ExtractedAccount:    &p.Entities.Account,
		ExtractedPayee:      &merchant,
		PredictedPayeeID:    txn.PayeeID,
		PredictedCategoryID: txn.CategoryID,
		AccountConfidence:   accountConfidence,
		PayeeConfidence:     &payeeConfidence,
		CategoryConfidence:  &categoryConfidence,
		Amount:              &amount,
		Source:              source,
	}
}

// predictionTrail is what each step decided and which model decided it, kept in
// the prediction's metadata so a person can see later why it came out as it did.
func predictionTrail(p model.TransactionCreatePayload) json.RawMessage {
	type check struct {
		Type       string   `json:"type,omitempty"`
		Confidence *float64 `json:"confidence,omitempty"`
		Model      string   `json:"model,omitempty"`
	}
	type verify struct {
		Confidence *float64 `json:"confidence,omitempty"`
		Model      string   `json:"model,omitempty"`
		Channel    string   `json:"channel,omitempty"`
		VPA        string   `json:"vpa,omitempty"`
		Ref        string   `json:"ref,omitempty"`
	}
	type predict struct {
		Source          model.MessagePredictionSource `json:"source"`
		Confidence      float64                       `json:"confidence"`
		PayeeConfidence *float64                      `json:"payeeConfidence,omitempty"`
		Model           string                        `json:"model,omitempty"`
	}
	trail, err := json.Marshal(struct {
		MessageSource string  `json:"messageSource,omitempty"`
		MessageID     string  `json:"messageId,omitempty"`
		Check         check   `json:"check"`
		Verify        verify  `json:"verify"`
		Predict       predict `json:"predict"`
	}{
		MessageSource: p.Message.Source,
		MessageID:     p.Message.ExternalID,
		Check:         check{Type: p.Verdict.Type, Confidence: p.Verdict.Confidence, Model: p.Verdict.Model},
		Verify: verify{
			Confidence: p.Entities.VerifiedConfidence, Model: p.Entities.VerifiedBy,
			Channel: p.Entities.Channel, VPA: p.Entities.VPA, Ref: p.Entities.Ref,
		},
		Predict: predict{
			Source: p.Prediction.Source, Confidence: p.Prediction.Confidence,
			PayeeConfidence: p.Prediction.PayeeConfidence, Model: p.Prediction.Model,
		},
	})
	if err != nil {
		return nil
	}
	return trail
}
