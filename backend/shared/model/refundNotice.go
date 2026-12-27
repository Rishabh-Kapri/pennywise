package model

import "github.com/google/uuid"

// RefundNotice is a shop's message that it is sending money back. Nothing is
// expected until a person agrees.
type RefundNotice struct {
	ID         uuid.UUID `json:"id"`
	Party      string    `json:"party"`
	Amount     float64   `json:"amount"`
	DueDate    *string   `json:"dueDate,omitempty"`
	Reference  string    `json:"reference,omitempty"`
	ReceivedOn string    `json:"receivedOn"`
	// Purchases are the payments it could be for, likeliest first.
	Purchases []ExpectedTransaction `json:"purchases"`
	// Likely is the one of Purchases it is about, when there is little doubt.
	Likely *uuid.UUID `json:"likely,omitempty"`
}

// RefundRead is what a message says about a refund.
type RefundRead struct {
	Party     string  `json:"party"`
	Amount    float64 `json:"amount"`
	DueDate   string  `json:"dueDate,omitempty"` // YYYY-MM-DD
	Reference string  `json:"reference,omitempty"`
	// Currency is as the message writes it. Blank when it doesn't say.
	Currency string `json:"currency,omitempty"`
	// Days is how long it says the money takes, Working when only working days
	// count. The worker turns them into DueDate.
	Days    int  `json:"days,omitempty"`
	Working bool `json:"working,omitempty"`
	// StoreCredit is money that goes to the shop's own wallet or gift card, so
	// no bank account will see it.
	StoreCredit bool `json:"storeCredit,omitempty"`
	// SourceKey names the message, and ReceivedOn the day it came.
	SourceKey  string `json:"-"`
	ReceivedOn string `json:"-"`
}

// RefundSavePayload is the payload of JobTypeRefundSave.
type RefundSavePayload struct {
	Message ReceivedMessage `json:"message"`
	Refund  RefundRead      `json:"refund"`
}
