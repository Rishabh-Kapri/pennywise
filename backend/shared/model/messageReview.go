package model

import (
	"encoding/json"

	"github.com/google/uuid"
)

// MessageReviewReason is why a message waits for a person. Review groups
// messages by it. Reviews parked before it existed have none.
type MessageReviewReason string

const (
	// ReviewReasonUnsure: check or verify gave an answer it wasn't sure of.
	ReviewReasonUnsure MessageReviewReason = "unsure"
	// ReviewReasonUnverified: the details read don't match the message.
	ReviewReasonUnverified MessageReviewReason = "unverified"
	// ReviewReasonNoCategory: predict couldn't pick one of the budget's categories.
	ReviewReasonNoCategory MessageReviewReason = "no_category"
	// ReviewReasonPredictOff: nothing on record knew the payee and predict is off.
	ReviewReasonPredictOff MessageReviewReason = "predict_off"
	// ReviewReasonStepFailed: a step kept failing until it ran out of attempts.
	ReviewReasonStepFailed MessageReviewReason = "step_failed"
	// ReviewReasonPossibleDuplicate: it may be a payment already added.
	ReviewReasonPossibleDuplicate MessageReviewReason = "possible_duplicate"
	// ReviewReasonUnknownAccount: no account ends in the digits it names.
	ReviewReasonUnknownAccount MessageReviewReason = "unknown_account"
	// ReviewReasonClosedAccount: it would put money in a closed account.
	ReviewReasonClosedAccount MessageReviewReason = "closed_account"
	// ReviewReasonForeignCurrency: the amount isn't in the budget's currency.
	ReviewReasonForeignCurrency MessageReviewReason = "foreign_currency"
	// ReviewReasonUnverifiedSender: the email's sender couldn't be
	// authenticated, so it may not be from the bank.
	ReviewReasonUnverifiedSender MessageReviewReason = "unverified_sender"
)

// MessageReview is what a person needs to decide about a parked message.
type MessageReview struct {
	Step       string              `json:"step"` // the step that stopped: check, extract, verify, predict or create
	Reason     MessageReviewReason `json:"reason,omitempty"`
	Confidence *float64            `json:"confidence,omitempty"`
	// Text is the message as a person reads it, keeping its line breaks.
	Text     string           `json:"text"`
	Entities *MessageEntities `json:"entities,omitempty"`
	// Unsure names the entities to double-check: amount, account, date, merchant.
	Unsure []string `json:"unsure,omitempty"`
	// Resume is the job that carries on if the person says continue. Nil when
	// the message lacks what a transaction needs, so it can only be entered by
	// hand or dismissed.
	Resume *MessageResume `json:"resume,omitempty"`
	// Suggestion is the model's answer when it wasn't enough to go on: its
	// payee and reasoning, without a category it couldn't match.
	Suggestion *MessagePrediction `json:"suggestion,omitempty"`
	// Draft is the transaction this message would make, for a person to finish
	// in Review with their own payee, category and account. Nil before the
	// details were read.
	Draft *TransactionCreatePayload `json:"draft,omitempty"`
	// DuplicateOf is the transaction this message may repeat.
	DuplicateOf *uuid.UUID `json:"duplicateOf,omitempty"`
	// Error is what failed, for ReviewReasonStepFailed.
	Error string `json:"error,omitempty"`
}

// MessageResume is the next job of a parked message, ready to queue. Its payload
// has its own RunID, because the rest of the run would otherwise share keys with
// the jobs of the run that parked.
type MessageResume struct {
	JobType        string          `json:"jobType"`
	Queue          string          `json:"queue"`
	IdempotencyKey string          `json:"idempotencyKey"`
	Payload        json.RawMessage `json:"payload"`
}
