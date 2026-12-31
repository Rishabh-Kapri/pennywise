package model

import "github.com/google/uuid"

// ExpectedPayment is money someone expects to get back: a refund on a
// purchase, a reimbursement, or money lent.
type ExpectedPayment struct {
	ID       uuid.UUID `json:"id"`
	Kind     string    `json:"kind"`
	Party    string    `json:"party"`
	Amount   float64   `json:"amount"`
	Received float64   `json:"received"`
	DueDate  *string   `json:"dueDate,omitempty"`
	Note     string    `json:"note,omitempty"`
	// RefundLimit is the most this refund can be, never less than it is now. It
	// excludes this refund, even when viewed from a matched credit.
	RefundLimit *float64 `json:"refundLimit,omitempty"`
	// Status is waiting, overdue, received or closed.
	Status string `json:"status"`
	// Transaction is the purchase or payment it's about.
	Transaction *ExpectedTransaction  `json:"transaction,omitempty"`
	Matches     []ExpectedTransaction `json:"matches"`
	// Suggestion is a posted credit that could be this one. Nothing is
	// matched until someone confirms it.
	Suggestion *ExpectedTransaction `json:"suggestion,omitempty"`
	// Why says what fits about the suggestion: both, payer (another amount
	// from them) or amount (the right one from someone else).
	Why string `json:"why,omitempty"`
	// Since is the day it was first expected.
	Since string `json:"since"`
	// Follow is what Pennywise makes of it so far, while it's open.
	Follow *ExpectedFollow `json:"follow,omitempty"`
}

// ExpectedFollow says where an open expected payment stands and why.
type ExpectedFollow struct {
	// State is watching (nothing to do), found (confirm a credit) or check
	// (it's late or quiet, so ask the other side).
	State string `json:"state"`
	Text  string `json:"text"`
}

// ExpectedTransaction is a posted transaction next to an expected payment.
type ExpectedTransaction struct {
	ID           uuid.UUID  `json:"id"`
	Date         string     `json:"date"`
	Payee        string     `json:"payee"`
	Account      string     `json:"account"`
	AccountID    uuid.UUID  `json:"accountId"`
	Amount       float64    `json:"amount"`
	CategoryID   *uuid.UUID `json:"categoryId,omitempty"`
	CategoryName string     `json:"categoryName,omitempty"`
	// CategoryParts is set when it's split; CategoryID is then the largest.
	CategoryParts CategoryParts `json:"categoryParts,omitempty"`
}

// ExpectedPaymentInput is what a person sets.
type ExpectedPaymentInput struct {
	Kind          string     `json:"kind"`
	Party         string     `json:"party"`
	Amount        float64    `json:"amount"`
	DueDate       *string    `json:"dueDate"`
	Note          string     `json:"note"`
	TransactionID *uuid.UUID `json:"transactionId"`
	Closed        bool       `json:"closed"`
	// Announced is a refund the shop itself told of, which needs no purchase.
	Announced bool `json:"-"`
}
