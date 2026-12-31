package model

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Payloads and results of the message pipeline's jobs. One message moves
// through them in order, each job carrying what the steps before it found:
//
//	message.received ──► message.extract ──► message.verify ──► message.lookup
//	  (is it a txn?)                                              │ hit   │ miss
//	                                                              │       ▼
//	                                                              │  message.predict
//	                                                              ▼       │
//	                              pipeline.report ◄── transaction.create ◄┘
//
// A bill, a new mandate or a failed autopay goes from message.extract to
// bill.save instead. A bill with a PDF goes to bill.read, then bill.save. A
// shop's refund message goes from message.extract to refund.save.
//
// Any step that ends the message early goes straight to pipeline.report. Check
// and verify can also park it there for a person (needs_review); continuing
// queues the step after the one that parked.

// MessageOutcome is how a message's trip through the pipeline ended.
type MessageOutcome string

const (
	MessageOutcomeNotTransaction MessageOutcome = "not_transaction"
	MessageOutcomeUnverified     MessageOutcome = "unverified"
	MessageOutcomeNoPrediction   MessageOutcome = "no_prediction"
	// MessageOutcomeNeedsReview: a step wasn't sure, so the message waits for a
	// person. Its report carries a MessageReview.
	MessageOutcomeNeedsReview        MessageOutcome = "needs_review"
	MessageOutcomeTransactionCreated MessageOutcome = "transaction_created"
	// MessageOutcomeTransactionDuplicate: the message matched a transaction that
	// already existed, so nothing new was added.
	MessageOutcomeTransactionDuplicate MessageOutcome = "transaction_duplicate"
	// MessageOutcomeStatement: the message was a statement; its PDFs went to
	// statement.fetch instead of becoming a transaction.
	MessageOutcomeStatement MessageOutcome = "statement"
	// MessageOutcomeBill: the message asked for a payment. It went to upcoming
	// bills (bill.save) and no transaction was made.
	MessageOutcomeBill MessageOutcome = "bill"
	// MessageOutcomeRefund: a shop said money is coming back. The user is asked
	// whether to expect it (refund.save) and no transaction was made.
	MessageOutcomeRefund MessageOutcome = "refund"
	// MessageOutcomeReceipt: a shop's receipt. It goes on the bank payment it
	// belongs to (receipt.match) and no transaction was made.
	MessageOutcomeReceipt MessageOutcome = "receipt"
)

// MessagePredictionSource is the step that produced a prediction.
type MessagePredictionSource string

const (
	MessagePredictionMemory    MessagePredictionSource = "memory"
	MessagePredictionPredictor MessagePredictionSource = "predictor"
	// MessagePredictionPerson is a person's choice in Review. Its transaction
	// is saved as entered by hand, and the choice is learned as confirmed.
	MessagePredictionPerson MessagePredictionSource = "person"
)

type InboundMessageType string

const (
	TransactionMessageType InboundMessageType = "transaction"
	StatementMessageType   InboundMessageType = "statement"
	BillMessageType        InboundMessageType = "bill"
	// MandateMessageType sets up an autopay. It is a bill once it says how much
	// is taken and when.
	MandateMessageType InboundMessageType = "mandate"
	// PaymentFailedMessageType says an automatic payment didn't go through.
	PaymentFailedMessageType InboundMessageType = "payment_failed"
	// RefundMessageType is a shop, not the bank, saying it is sending money back.
	RefundMessageType InboundMessageType = "refund"
)

// MessageVerdict is the answer of the "is it a transaction" step.
type MessageVerdict struct {
	MessageType   InboundMessageType `json:"messageType"`
	IsTransaction bool               `json:"isTransaction"`
	Type          string             `json:"type"` // debit | credit
	Confidence    *float64           `json:"confidence,omitempty"`
	Model         string             `json:"model,omitempty"` // the model that answered
}

// MessageEntities are the fields extracted from a message.
type MessageEntities struct {
	Account  string    `json:"account"`
	Merchant string    `json:"merchant"`
	Amount   float64   `json:"amount"`
	Date     time.Time `json:"date"`
	Currency string    `json:"currency,omitempty"`
	// The verify step adds these. Blank means it couldn't tell.
	Channel string `json:"channel,omitempty"` // UPI, CARD, NEFT, IMPS or NACH
	VPA     string `json:"vpa,omitempty"`
	Ref     string `json:"ref,omitempty"` // UPI RRN, IMPS ref, NEFT UTR: unique per payment
	// VerifiedConfidence is how sure verify was that the details match the
	// message, and VerifiedBy the model that said so.
	VerifiedConfidence *float64 `json:"verifiedConfidence,omitempty"`
	VerifiedBy         string   `json:"verifiedBy,omitempty"`
}

// MessagePrediction is the payee and category chosen for a message.
type MessagePrediction struct {
	PayeeName string `json:"payeeName"`
	// CategoryID is the category the step matched in the budget. The API
	// uses it over CategoryName, which two categories may share. Jobs queued
	// before it existed carry only the name.
	CategoryID   *uuid.UUID              `json:"categoryId,omitempty"`
	CategoryName string                  `json:"categoryName"`
	Confidence   float64                 `json:"confidence"` // in the category
	Source       MessagePredictionSource `json:"source"`
	// PayeeConfidence is set when the step scored the payee on its own.
	PayeeConfidence *float64 `json:"payeeConfidence,omitempty"`
	Reasoning       string   `json:"reasoning,omitempty"`
	Model           string   `json:"model,omitempty"`
}

// MessageExtractPayload is the payload of JobTypeMessageExtract.
type MessageExtractPayload struct {
	Message ReceivedMessage `json:"message"`
	Verdict MessageVerdict  `json:"verdict"`
}

// MessageEntitiesPayload is the payload of JobTypeMessageVerify,
// JobTypeMessageLookup and JobTypeMessagePredict.
type MessageEntitiesPayload struct {
	Message  ReceivedMessage `json:"message"`
	Verdict  MessageVerdict  `json:"verdict"`
	Entities MessageEntities `json:"entities"`
}

// TransactionCreatePayload is the payload of JobTypeTransactionCreate.
type TransactionCreatePayload struct {
	Message    ReceivedMessage   `json:"message"`
	Verdict    MessageVerdict    `json:"verdict"`
	Entities   MessageEntities   `json:"entities"`
	Prediction MessagePrediction `json:"prediction"`
	// Source is what the bank text itself states, for learning.
	Source *MessageSource `json:"source,omitempty"`
	// DisplayText is the message as a person reads it, for a review.
	DisplayText string `json:"displayText,omitempty"`
	// AllowDuplicate is a person saying this isn't the payment it looked like,
	// so the match on another channel's message is skipped.
	AllowDuplicate bool `json:"allowDuplicate,omitempty"`
	// SameAs is a person saying it is this transaction, so the message is
	// recorded on it and nothing is added.
	SameAs *uuid.UUID `json:"sameAs,omitempty"`
	// AllowForeignCurrency is a person saying to add the amount as it is,
	// though the message gave it in another currency.
	AllowForeignCurrency bool `json:"allowForeignCurrency,omitempty"`
	// AllowUnverifiedSender is a person saying an email whose sender couldn't
	// be authenticated is real.
	AllowUnverifiedSender bool `json:"allowUnverifiedSender,omitempty"`
	// AccountID and CategoryID are what a person chose in Review. They win over
	// the account read from the message and the category named in Prediction.
	AccountID  *uuid.UUID `json:"accountId,omitempty"`
	CategoryID *uuid.UUID `json:"categoryId,omitempty"`
}

// MessageSource is the bank text behind a transaction and what the pipeline
// read from it. Blank fields mean it couldn't tell. Merchant is the lookup key's
// merchant (narration.LookupMerchant), so a UPI source holds its VPA there.
type MessageSource struct {
	SMSOrigin   *SMSOrigin `json:"smsOrigin,omitempty"`
	MailAccount string     `json:"-"`
	// Kind is transaction_sources.kind. Blank for messages that aren't bank
	// text from a mailbox or phone (the API), which get no source row.
	Kind        string     `json:"kind,omitempty"`
	Text        string     `json:"text"`
	Channel     string     `json:"channel,omitempty"`
	Merchant    string     `json:"merchant,omitempty"`
	VPA         string     `json:"vpa,omitempty"`
	Ref         string     `json:"ref,omitempty"`
	AccountHint string     `json:"accountHint,omitempty"`
	Direction   string     `json:"direction,omitempty"`
	Amount      string     `json:"amount,omitempty"` // decimal text, e.g. "1196.52"
	Currency    string     `json:"currency,omitempty"`
	OccurredOn  *time.Time `json:"occurredOn,omitempty"`
	OccurredAt  *time.Time `json:"occurredAt,omitempty"`
}

// IsUncategorized reports whether a category name is the catch-all, which says
// nothing worth learning about a merchant.
func IsUncategorized(name string) bool {
	return strings.EqualFold(strings.TrimSpace(name), "Uncategorized")
}

// PipelineReportPayload is the payload of JobTypePipelineReport: how one
// message ended, for the pipeline run history.
type PipelineReportPayload struct {
	Message ReceivedMessage `json:"message"`
	Outcome MessageOutcome  `json:"outcome"`
	Reason  string          `json:"reason,omitempty"`
	// TransactionIDs is set when the outcome is MessageOutcomeTransactionCreated
	// or MessageOutcomeTransactionDuplicate.
	TransactionIDs []uuid.UUID `json:"transactionIds,omitempty"`
	// Review is set when the outcome is MessageOutcomeNeedsReview.
	Review *MessageReview `json:"review,omitempty"`
	// Learn queues transaction.learn once the outcome is recorded.
	Learn *TransactionLearnPayload `json:"learn,omitempty"`
}

// MessageStepResult is the result stored on a pipeline job: what it decided
// and which job, if any, it queued next.
type MessageStepResult struct {
	// Output is what this step produced: the verdict, the extracted details,
	// the prediction. Its shape depends on the step.
	Output      any            `json:"output,omitempty"`
	NextJobType string         `json:"nextJobType,omitempty"`
	NextJobID   *uuid.UUID     `json:"nextJobId,omitempty"`
	Outcome     MessageOutcome `json:"outcome,omitempty"`
}

// BudgetCurrency is every budget's currency. Amounts in messages in another
// currency go to Review rather than being booked as if they were in it.
const BudgetCurrency = "INR"

// TransactionCreateResult is what transaction.create produced.
type TransactionCreateResult struct {
	TransactionIDs []uuid.UUID `json:"transactionIds"`
	// Created is false when the transaction was already there.
	Created bool `json:"created"`
	// Duplicate: it was there before this job started, so this message added
	// nothing. A retry finding the row its own earlier attempt saved isn't one.
	Duplicate bool `json:"duplicate,omitempty"`
	// ExistingSince is when an already-present transaction was saved.
	ExistingSince time.Time `json:"-"`
	// PossibleDuplicateOf is a transaction from another channel that may be
	// this payment, when the times needed to be sure are missing. Nothing was
	// created; the message waits for a person.
	PossibleDuplicateOf *uuid.UUID `json:"possibleDuplicateOf,omitempty"`
	// PossibleDuplicateReason says why, for the person reviewing it.
	PossibleDuplicateReason string `json:"possibleDuplicateReason,omitempty"`
	// UnknownAccount is the account the message names when no account in the
	// budget ends in its digits. Nothing was created; the message waits for a
	// person to pick the account.
	UnknownAccount *string `json:"unknownAccount,omitempty"`
	// ClosedAccount says which closed account the payment would put money in:
	// the one chosen for it, or the other side of a transfer. Nothing was
	// created; a person reopens the account or picks another.
	ClosedAccount string `json:"closedAccount,omitempty"`
	// UnknownCategory is the category the prediction named when it isn't one
	// a transaction can be filed under (hidden, deleted, Ready to Assign, or
	// a name two categories share). Nothing was created; a person picks one.
	UnknownCategory *string `json:"unknownCategory,omitempty"`
	// ForeignCurrency is the currency the message gave the amount in, when
	// it isn't BudgetCurrency. Nothing was created; a person converts it.
	ForeignCurrency *string `json:"foreignCurrency,omitempty"`
	// UnverifiedSender is the From of an email whose sender couldn't be
	// authenticated. Nothing was created; a person decides.
	UnverifiedSender *string `json:"unverifiedSender,omitempty"`
	// Learn is what to learn from it. Not stored with the job's result.
	Learn *TransactionLearnPayload `json:"-"`
}

// TransactionLearnPayload is the payload of JobTypeTransactionLearn.
type TransactionLearnPayload struct {
	TransactionID uuid.UUID  `json:"transactionId"`
	PayeeID       uuid.UUID  `json:"payeeId"`
	CategoryID    *uuid.UUID `json:"categoryId,omitempty"`
	// Source is the bank text the pipeline read. Nil when the user is
	// correcting or approving a transaction.
	Source *MessageSource `json:"source,omitempty"`
	// Confirmed: this came from the user, so it replaces what the alias says.
	Confirmed bool `json:"confirmed,omitempty"`
	// Split: the payment covered several categories, so it teaches none.
	Split bool `json:"split,omitempty"`
}

// IdempotencyKey identifies msg within a budget. Every pipeline job for the
// message uses it: the dedupe index includes the job type, so a retried step
// re-queues nothing and one key can't collide across steps.
func (m ReceivedMessage) IdempotencyKey(budgetID uuid.UUID) string {
	key := fmt.Sprintf("%s:%s:%s:%s", budgetID, m.Source, m.Provider, m.ExternalID)
	if m.RunID != "" {
		key += ":run:" + m.RunID
	}
	return key
}
