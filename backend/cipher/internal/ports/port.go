// This port defines the contract for an email extract flow
package ports

import (
	"cmp"
	"context"
	"encoding/json"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

// Message is the text a pipeline step reads.
type Message struct {
	// Body is the text to read (an email's HTML already turned into text).
	Body string `json:"body"`
	// Lines is an email's body with its line breaks, which Body joins without a
	// space. Blank when it is the same as Body.
	Lines string `json:"lines,omitempty"`
	// Subject is an email's subject on one line, or blank.
	Subject string `json:"subject,omitempty"`
	// Source is model.ReceivedMessage.Source: email, sms or api.
	Source string `json:"source"`
	Sender string `json:"sender"` // bank email address, SMS sender, ...
}

// Text is what a model reads: the body, under its subject when it has one.
func (m Message) Text() string {
	return m.under(m.Body)
}

// LinesText is Text with an email's line breaks, for a reader that goes word by
// word: in Text the last word of a line and the first of the next are one.
func (m Message) LinesText() string {
	return m.under(cmp.Or(m.Lines, m.Body))
}

func (m Message) under(body string) string {
	if m.Subject == "" {
		return body
	}
	return "Subject: " + m.Subject + "\n\n" + body
}

type (
	TransactionType string
	MessageType     string
)

// What the check step says a message is. A statement isn't a transaction: the
// worker routes it to the statement path instead of extracting it.
const (
	TransactionMessageType MessageType = "transaction"
	StatementMessageType   MessageType = "statement"
	// BillMessageType asks for a payment that hasn't been made.
	BillMessageType MessageType = "bill"
	// MandateMessageType confirms an autopay was set up.
	MandateMessageType MessageType = "mandate"
	// PaymentFailedMessageType says an automatic payment didn't go through.
	PaymentFailedMessageType MessageType = "payment_failed"
	// ReceiptMessageType confirms something already paid for or ordered.
	ReceiptMessageType MessageType = "receipt"
	// RefundMessageType is a shop saying it is sending money back.
	RefundMessageType MessageType = "refund"
	// NoneMessageType is anything else.
	NoneMessageType MessageType = "none"
)

type TxnVerdict struct {
	MessageType   MessageType     `json:"messageType"` //
	IsTransaction bool            `json:"isTransaction"`
	Type          TransactionType `json:"type"`
	Confidence    *float64        `json:"confidence,omitempty"` // between 0 - 1
	// Usage is what the model call behind this verdict cost. Nil for adapters
	// that make no paid call (regex, noop).
	Usage *Usage `json:"usage,omitempty"`
}

// Usage of one model call, as the provider reported it.
type Usage struct {
	Provider         string   `json:"provider,omitempty"`
	Model            string   `json:"model"`
	InputTokens      int      `json:"inputTokens"`
	OutputTokens     int      `json:"outputTokens"`
	CacheReadTokens  *int     `json:"cacheReadTokens"`
	CacheWriteTokens *int     `json:"cacheWriteTokens"`
	Cost             *float64 `json:"cost,omitempty"` // nil when the provider doesn't report one
}

// Defines the port that checks whether the current input provided is a transaction or not
type CheckTransaction interface {
	Check(ctx context.Context, msg Message) (TxnVerdict, error)
}

const (
	DebitTransactionType  TransactionType = "debit"
	CreditTransactionType TransactionType = "credit"
)

type ExtractedEntities struct {
	Account   string    `json:"account"`
	Merchant  string    `json:"merchant"`
	Currency  string    `json:"currency"`
	Amount    float64   `json:"amount"`
	Timestamp time.Time `json:"timestamp"`
	// Channel, VPA and Ref come from the verify step. Blank means unknown.
	Channel string `json:"channel,omitempty"`
	VPA     string `json:"vpa,omitempty"`
	Ref     string `json:"ref,omitempty"`
	// Direction is the check step's debit or credit, set for predict only.
	Direction string `json:"direction,omitempty"`
	Usage     *Usage `json:"usage"`
}

type ExtractTxn interface {
	Extract(ctx context.Context, msg Message) (ExtractedEntities, error)
	// ExtractBill reads who asks for how much by when. A zero amount or a blank
	// date means the message doesn't say.
	ExtractBill(ctx context.Context, msg Message) (model.BillNotice, error)
	// ExtractRefund reads who is sending how much back. What the message
	// doesn't say is left blank.
	ExtractRefund(ctx context.Context, msg Message) (model.RefundRead, error)
}

type VerifyResult struct {
	Valid      bool    `json:"valid"`
	Confidence float64 `json:"confidence"`
	// What verify could add. Blank means it couldn't tell. Account is only set
	// when extract left it blank.
	Channel string `json:"channel,omitempty"`
	VPA     string `json:"vpa,omitempty"`
	Ref     string `json:"ref,omitempty"`
	Account string `json:"account,omitempty"`
	Model   string `json:"model,omitempty"` // the model that answered
}

type Verifier interface {
	Verify(ctx context.Context, msg Message, entities ExtractedEntities) (VerifyResult, error)
}

type PredictionResult struct {
	PayeeName string `json:"payeeName"`
	// CategoryID is the budget category CategoryName was matched to. Nil
	// when there is none.
	CategoryID   *uuid.UUID `json:"categoryId,omitempty"`
	CategoryName string     `json:"categoryName"`
	Confidence   float64    `json:"confidence"` // in the category
	// PayeeConfidence is set when the model scored the payee on its own.
	PayeeConfidence *float64 `json:"payeeConfidence,omitempty"`
	Reasoning       string   `json:"reasoning,omitempty"`
	Model           string   `json:"model,omitempty"`
}

// MemoryLookup finds a payee and category from what the budget already knows:
// payee rules first, then similar past transactions. found is false on a miss,
// which sends the message to the Predictor; a miss is not an error.
type MemoryLookup interface {
	Lookup(
		ctx context.Context,
		msg Message,
		entities ExtractedEntities,
	) (result PredictionResult, found bool, err error)
}

// PredictTxn picks a payee and category when memory has no answer. An empty
// CategoryName means it couldn't decide, which ends the message without a
// transaction; errors are for calls that failed and are worth retrying.
type PredictTxn interface {
	Predict(ctx context.Context, msg Message, entities ExtractedEntities) (PredictionResult, error)
}

// ReceiptPages turns attached photos and PDFs into the pages ReceiptReader
// reads. Its CodeInvalidArgument errors are shown to the user.
type ReceiptPages interface {
	Pages(ctx context.Context, files [][]byte) ([][]byte, error)
}

// BillPages turns a bill's PDF into its first pages, as pictures for BillReader,
// and the text stored in them, blank for a scan. Its CodeInvalidArgument errors
// are shown to the user.
type BillPages interface {
	BillPages(ctx context.Context, pdf []byte) (pages [][]byte, text string, err error)
}

// BillReader reads who to pay, how much and by when. text is the pages' own
// text when there is any: pictures show what belongs together, text has every
// digit right. What it couldn't find is blank.
type BillReader interface {
	ReadBill(ctx context.Context, pages [][]byte, text string) (model.BillNotice, error)
}

// ReceiptReader copies what a receipt prints. pages are JPEGs, upright and in order.
type ReceiptReader interface {
	ReadReceipt(ctx context.Context, pages [][]byte) (model.Receipt, error)
}

// EmailedReceiptReader also reads a receipt that came as an email's text.
type EmailedReceiptReader interface {
	ReceiptReader
	ReadReceiptText(ctx context.Context, text string) (model.Receipt, error)
}

// ReceiptSorter gives a receipt's items their category, leaving out those none fits.
type ReceiptSorter interface {
	// It also names each in plain words, taking one of known when that is the
	// same thing.
	SortReceipt(ctx context.Context, r model.Receipt, categories []model.CategorySimplified, known []string) (model.Receipt, error)
	// SortLikeBefore files items again, going by where people put similar
	// things. There is one pick for each item, in order.
	SortLikeBefore(ctx context.Context, items []model.ReceiptItem, categories []model.CategorySimplified, past []PastAnswer) ([]ReceiptPick, error)
}

// PastAnswer is where a person put something.
type PastAnswer struct {
	Thing string
	From  *uuid.UUID // where it was suggested, when they moved it
	To    uuid.UUID
	// Disputed: people file this thing differently.
	Disputed bool
}

// ReceiptPick is an item's category, nil when none fits, and the past answer
// it follows, if any.
type ReceiptPick struct {
	CategoryID *uuid.UUID
	Like       *PastAnswer
}

// StatementImport reads a bank or card statement PDF.
type StatementImport interface {
	// ExtractStatement returns the statement's sections and rows. A locked PDF is
	// opened with the first of passwords that works; the response says which
	// (PasswordIndex), or -1 when it needed none.
	ExtractStatement(ctx context.Context, pdf []byte, passwords []string) (model.StatementExtractResponse, error)
}

// FileKind is what a file somebody added is.
type FileKind string

const (
	FileStatement FileKind = "statement"
	FileReceipt   FileKind = "receipt" // or a bill
	FileOther     FileKind = "other"
)

// FileVerdict is what a file looks like, and why.
type FileVerdict struct {
	Kind FileKind `json:"kind"`
	Why  string   `json:"why,omitempty"`
}

// FileIdentifier tells a statement from a receipt by the first page: its text,
// or a JPEG or PNG of it when it has none.
type FileIdentifier interface {
	IdentifyFile(ctx context.Context, text string, page []byte) (FileVerdict, error)
}

// Decider is a model that weighs facts and answers in schema's shape. Whoever
// asks writes the prompt, and passes every word that came from the user or a
// bank through Hide, all at once, and category names through CategoryText.
type Decider interface {
	AskJSON(ctx context.Context, system, user string, schema json.RawMessage) (string, error)
	// Hide gives texts as the model may see them, and what puts the real words
	// back into its answer.
	Hide(texts []string) (shown []string, restore func(string) string)
	// CategoryText is a category's name or description as the model may see it.
	CategoryText(text string) string
}
