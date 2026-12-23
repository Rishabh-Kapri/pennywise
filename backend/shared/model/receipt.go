package model

import (
	"time"

	"github.com/google/uuid"
)

// Receipt is what a model read off a receipt's pages. Amounts are as printed.
type Receipt struct {
	Shop  string        `json:"shop,omitempty"`
	Date  string        `json:"date,omitempty"` // YYYY-MM-DD, or blank when it prints none
	Items []ReceiptItem `json:"items"`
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
	DocumentIDs   []uuid.UUID `json:"documentIds"`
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
