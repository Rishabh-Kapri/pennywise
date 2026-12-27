package model

import (
	"encoding/json"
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
// bill.save instead. A bill with a PDF goes to bill.read, then bill.save.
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

// CounterpartyAliasMatch is what a lookup key resolves to.
type CounterpartyAliasMatch struct {
	PayeeName    string
	CategoryID   uuid.UUID
	CategoryName string
	Source       string // learning_source: AliasSourceManual or AliasSourceLearned
}

// Who made a counterparty alias (counterparty_aliases.learning_source).
const (
	AliasSourceManual  = "MANUAL"
	AliasSourceLearned = "AUTO_LEARNED"
)

// SourceMatchQuery looks for a transaction that another channel's message
// already created: same account and signed amount, a source of the other kind
// on the same day. Text is this message's, so a retry finds what it attached.
type SourceMatchQuery struct {
	BudgetID  uuid.UUID
	AccountID uuid.UUID
	Amount    float64
	Kind      string // this message's kind: EMAIL or SMS
	On        time.Time
	Text      string
}

// UnsourcedMatch is a transaction made by hand or from a receipt or statement,
// with no email or SMS behind it.
type UnsourcedMatch struct {
	TransactionID uuid.UUID
	Date          string // YYYY-MM-DD
	PayeeName     string
	Amount        float64
}

// SourceMatchCandidate is a transaction SourceMatchQuery found, and when its
// other-channel message says the payment happened (nil without a time).
type SourceMatchCandidate struct {
	TransactionID uuid.UUID
	PayeeID       *uuid.UUID
	CategoryID    *uuid.UUID
	CreatedAt     time.Time
	OccurredAt    *time.Time
	// Ref is the bank reference the other message gave; blank without one.
	Ref string
	// Kind, PayeeName and Date describe it to a person deciding about it.
	Kind      string // EMAIL or SMS
	PayeeName string
	Date      string // YYYY-MM-DD
}

// PastPaymentQuery asks for a budget's earlier UPI payments (money out) of
// between MinAmount and MaxAmount, dated on or after Since, that a person has
// approved or made.
type PastPaymentQuery struct {
	BudgetID  uuid.UUID
	MinAmount float64 // positive
	MaxAmount float64 // positive
	Since     time.Time
	Limit     int
}

// PastPayment is one transaction PastPaymentQuery found, with what its bank
// text said about who was paid.
type PastPayment struct {
	TransactionID uuid.UUID
	Merchant      string // key form; a UPI source may hold its VPA here
	VPA           string
	PayeeName     string
	CategoryName  string
	Amount        float64 // positive
	OccurredAt    *time.Time
}

// IsUncategorized reports whether a category name is the catch-all, which says
// nothing worth learning about a merchant.
func IsUncategorized(name string) bool {
	return strings.EqualFold(strings.TrimSpace(name), "Uncategorized")
}

// LookupKey is the "CHANNEL | MERCHANT" a transaction's bank text gave.
type LookupKey struct {
	Channel  string
	Merchant string
}

// CounterpartyAliasConfirm is the user saying who a lookup key is.
type CounterpartyAliasConfirm struct {
	BudgetID   uuid.UUID
	Channel    string
	Merchant   string
	PayeeID    uuid.UUID
	CategoryID *uuid.UUID
	// Split: the payment covered several categories, so the payee's known
	// category stands.
	Split bool
}

// CounterpartyAliasLearn is one sighting of a lookup key.
type CounterpartyAliasLearn struct {
	BudgetID   uuid.UUID
	Channel    string
	Merchant   string
	PayeeID    uuid.UUID
	CategoryID *uuid.UUID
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
