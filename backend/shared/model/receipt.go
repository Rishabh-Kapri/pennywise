package model

import (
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
}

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
}

type ReceiptStatus string

const (
	ReceiptNotRead ReceiptStatus = "none"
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
