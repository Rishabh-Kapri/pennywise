package model

import (
	"slices"
	"time"

	"github.com/google/uuid"
)

// Receipt is what a model read off a receipt's pages. Amounts are as printed.
type Receipt struct {
	Currency string        `json:"currency,omitempty"` // ISO 4217, blank when unknown
	Shop     string        `json:"shop,omitempty"`
	Date     string        `json:"date,omitempty"` // YYYY-MM-DD, or blank when it prints none
	Items    []ReceiptItem `json:"items"`
	// Extras change what is paid without being bought: delivery, tax added on
	// top, tips, discounts (negative).
	Extras []ReceiptExtra `json:"extras,omitempty"`
	Total  float64        `json:"total"`
}

type ReceiptItem struct {
	Name   string  `json:"name"`
	Amount float64 `json:"amount"` // for the whole line, not each
	// CategoryID is where the item belongs, nil when no category fits.
	CategoryID *uuid.UUID `json:"categoryId,omitempty"`

	// What is the thing in plain words, without a brand: "laundry detergent".
	What string `json:"what,omitempty"`
	// SuggestedID is the category the item was given when it was read. A person
	// may have moved it since; ChosenBy is who.
	SuggestedID *uuid.UUID `json:"suggestedId,omitempty"`
	ChosenBy    *uuid.UUID `json:"chosenBy,omitempty"`
	// Ask: people file such things differently, so nothing was picked.
	Ask bool `json:"ask,omitempty"`
	// Line is the item's place on the receipt, from 1. It is set when shown.
	Line int `json:"line,omitempty"`
}

type ReceiptExtra struct {
	Name   string  `json:"name"`
	Amount float64 `json:"amount"`
	// Included: a discount the item prices already have. It is set when shown.
	Included bool `json:"included,omitempty"`
}

// ReceiptReadPayload is the receipt.read payload. It has no file: jobs are
// kept, and a receipt the user deletes must not live on in one. Cipher fetches
// the documents from /api/transactions/:id/receipt/files/:docId.
type ReceiptReadPayload struct {
	TransactionID uuid.UUID   `json:"transactionId"`
	DocumentIDs   []uuid.UUID `json:"documentIds,omitempty"`
	// UploadID is set instead for a bill added on its own (ReceiptUpload). Its
	// file is at /api/receipts/:id/file, and receipt.save follows.
	UploadID *uuid.UUID `json:"uploadId,omitempty"`
	// Trigger is why it is read, blank when someone asked for this one and waits.
	Trigger ReceiptTrigger `json:"trigger,omitempty"`
	// Model is the one the owner picked for this reading. Nil: the usual one.
	Model *ReceiptModel `json:"model,omitempty"`
}

// ReceiptModel is a model picked to read one receipt with. Categories are still
// chosen by the usual model.
type ReceiptModel struct {
	ID uuid.UUID `json:"modelId"`
	// IgnorePrivacy sends it the receipt even if its privacy settings keep
	// receipts from it. For this reading only.
	IgnorePrivacy bool `json:"ignorePrivacy,omitempty"`
}

// ReceiptTrigger marks a reading nobody is waiting for. Those are done one at a
// time, so they don't crowd the owner's AI server.
type ReceiptTrigger string

const (
	// ReceiptAttached: it was just attached. Without a model for receipts it is
	// left unread, since nobody asked.
	ReceiptAttached ReceiptTrigger = "attached"
	// ReceiptCatchUp: someone asked for all the unread ones.
	ReceiptCatchUp ReceiptTrigger = "catch_up"
)

// ReceiptSavePayload is the receipt.save payload.
type ReceiptSavePayload struct {
	UploadID uuid.UUID `json:"uploadId"`
}

// ReceiptRememberPayload is the receipt.remember payload.
type ReceiptRememberPayload struct {
	TransactionID uuid.UUID `json:"transactionId"`
}

// ReceiptRead is the latest reading of a transaction's receipts. Until Receipt
// or Error is set, it is still being read.
type ReceiptRead struct {
	TransactionID uuid.UUID
	DocumentIDs   []uuid.UUID
	RequestedBy   uuid.UUID
	Receipt       *Receipt
	Error         string
	RequestedAt   time.Time
	JobID         *uuid.UUID
	// JobStatus is empty when the job is gone.
	JobStatus string
	Attempts  int
	// PrivacyIgnored: the owner sent it past the model's privacy settings.
	PrivacyIgnored bool
}

// Pending: the job reading it is waiting for its turn or running.
func (r ReceiptRead) Pending() bool { return r.JobStatus == "queued" || r.JobStatus == "running" }

// Placed: a person chose where one of its items goes, which another reading
// would lose.
func (r ReceiptRead) Placed() bool {
	return r.Receipt != nil && slices.ContainsFunc(r.Receipt.Items, func(it ReceiptItem) bool { return it.ChosenBy != nil })
}

// DocumentReading is what the document library shows of a reading.
type DocumentReading struct {
	Status ReceiptStatus `json:"status"`
	Error  string        `json:"error,omitempty"`
	Shop   string        `json:"shop,omitempty"`
	Date   string        `json:"date,omitempty"`
	Items  []ReadItem    `json:"items,omitempty"`
	// Extras are charges and discounts (negative).
	Extras []ReceiptExtra `json:"extras,omitempty"`
	Total  float64        `json:"total,omitempty"`
	// Problem is what doesn't add up, in words.
	Problem string `json:"problem,omitempty"`
	// Run is how it was read, nil when no model was asked yet.
	Run *ReadingRun `json:"run,omitempty"`
}

// ReadingRun is the technical side of a reading.
type ReadingRun struct {
	RequestedAt    time.Time     `json:"requestedAt"`
	Attempts       int           `json:"attempts"`
	PrivacyIgnored bool          `json:"privacyIgnored,omitempty"`
	Calls          []ReadingCall `json:"calls"`
}

// ReadingCall is one model call of a reading, failed ones too.
type ReadingCall struct {
	JobID        uuid.UUID       `json:"-"`
	Purpose      LLMUsagePurpose `json:"purpose"`
	Provider     string          `json:"provider"`
	Model        string          `json:"model"`
	Cloud        bool            `json:"cloud"`
	Status       LLMUsageStatus  `json:"status"`
	LatencyMs    int             `json:"latencyMs"`
	InputTokens  *int            `json:"inputTokens,omitempty"`
	OutputTokens *int            `json:"outputTokens,omitempty"`
	CostMicros   *int64          `json:"costMicros,omitempty"`
	StopReason   string          `json:"stopReason,omitempty"`
	// Error is the provider's, for the budget's owner only.
	Error     string    `json:"error,omitempty"`
	StartedAt time.Time `json:"startedAt"`
}

// ReadItem is one line of a receipt.
type ReadItem struct {
	Name     string  `json:"name"`
	What     string  `json:"what,omitempty"`
	Amount   float64 `json:"amount"`
	Category string  `json:"category,omitempty"`
}

// PurchaseRecord is a payment with a receipt, as it is filed now.
type PurchaseRecord struct {
	TransactionID uuid.UUID
	Payee         string
	// Categories has several when the payment is split.
	Categories []string
	Items      []ReadItem // without amounts
}

// ReceiptAutomation is a budget's choice about reading receipts, and what is left to read.
type ReceiptAutomation struct {
	// Enabled: receipts are read as soon as they're attached.
	Enabled bool `json:"enabled"`
	// CanEdit: only the owner decides, since their AI models do the reading.
	CanEdit bool `json:"canEdit"`
	// Unread is how many payments have a receipt that was never read.
	Unread int `json:"unread"`
}

type ReceiptStatus string

const (
	ReceiptNotRead ReceiptStatus = "none"
	// ReceiptQueued is only told apart from reading in the document library.
	ReceiptQueued  ReceiptStatus = "queued"
	ReceiptReading ReceiptStatus = "reading"
	ReceiptReady   ReceiptStatus = "ready"
	ReceiptFailed  ReceiptStatus = "failed"
)

// ReceiptView is GET /api/transactions/:id/receipt.
type ReceiptView struct {
	Status     ReceiptStatus      `json:"status"`
	Error      string             `json:"error,omitempty"`
	Suggestion *ReceiptSuggestion `json:"suggestion,omitempty"`
}

// ReceiptSuggestion divides a payment by what its receipt says was bought.
type ReceiptSuggestion struct {
	Shop string `json:"shop,omitempty"`
	Date string `json:"date,omitempty"`
	// Parts add up to the payment. Empty when Problem is set.
	Parts []ReceiptPart `json:"parts"`
	// Shared is the delivery, tax and discounts spread over the parts.
	Shared float64 `json:"shared"`
	// Problem is why nothing is suggested, in words. Items then holds what was
	// read, so the user can see where it went wrong.
	Problem string        `json:"problem,omitempty"`
	Items   []ReceiptItem `json:"items,omitempty"`
}

// ReceiptPart is one category's share and the items in it. CategoryID is nil
// for items no category fits, which the user has to place.
type ReceiptPart struct {
	CategoryID *uuid.UUID    `json:"categoryId"`
	Amount     float64       `json:"amount"`
	Items      []ReceiptItem `json:"items"`
}

// ReceiptUpload is a bill added on its own. It is read, then becomes a
// transaction or joins the payment it belongs to.
type ReceiptUpload struct {
	ID          uuid.UUID
	BudgetID    uuid.UUID
	AccountID   uuid.UUID
	UploadedBy  uuid.UUID
	MimeType    string
	SizeBytes   int64
	StoragePath string
	ContentHash string
	JobID       *uuid.UUID
	Receipt     *Receipt
	// Problem is why it waits for a person, in words for them.
	Problem       string
	TransactionID *uuid.UUID
	DocumentID    *uuid.UUID
	Matched       bool
	Hidden        bool
	RequestedAt   time.Time
	CreatedAt     time.Time
}

// ReceiptUploadOutcome is what became of a bill, without anything read off it
// but the number of items.
type ReceiptUploadOutcome struct {
	ID         uuid.UUID
	UploadedBy uuid.UUID
	Problem    string
	Matched    bool
	Items      *int
	// TransactionID is nil until it has one. Deleted says that one is gone.
	TransactionID *uuid.UUID
	Deleted       bool
}

type ReceiptUploadStatus string

const (
	ReceiptUploadReading ReceiptUploadStatus = "reading"
	// ReceiptUploadWaiting: a person has to finish it.
	ReceiptUploadWaiting ReceiptUploadStatus = "waiting"
	ReceiptUploadAdded   ReceiptUploadStatus = "added"   // became a transaction
	ReceiptUploadMatched ReceiptUploadStatus = "matched" // joined a payment
)

// ReceiptUploadView is a bill as GET /api/receipts lists it.
type ReceiptUploadView struct {
	ID        uuid.UUID           `json:"id"`
	Status    ReceiptUploadStatus `json:"status"`
	AccountID uuid.UUID           `json:"accountId"`
	MimeType  string              `json:"mimeType"`
	CreatedAt time.Time           `json:"createdAt"`
	// Problem and Draft are for one that waits: why, and what was read.
	Problem string        `json:"problem,omitempty"`
	Draft   *ReceiptDraft `json:"draft,omitempty"`
	// Payments are ones it may belong to, when it waits.
	Payments []ReceiptPayment `json:"payments,omitempty"`
	// Transaction is what it became or joined.
	Transaction *ReceiptPayment `json:"transaction,omitempty"`
}

// ReceiptDraft is the transaction a bill asks for. Blank fields weren't read.
type ReceiptDraft struct {
	Shop   string  `json:"shop"`
	Date   string  `json:"date"` // YYYY-MM-DD
	Amount float64 `json:"amount"`
	// CategoryID is where all of it goes, or the most of it when Parts is set.
	CategoryID *uuid.UUID `json:"categoryId"`
	// Parts divide it when the items belong to more than one category.
	Parts CategoryParts `json:"parts,omitempty"`
}

// ReceiptPayment is a payment a bill belongs to, or may.
type ReceiptPayment struct {
	ID     uuid.UUID `json:"id"`
	Payee  string    `json:"payee"`
	Date   string    `json:"date"`
	Amount float64   `json:"amount"` // without its sign
	// HasDocuments: something is attached to it already.
	HasDocuments bool `json:"hasDocuments"`
}
