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
	// Status is waiting, overdue, received or closed.
	Status string `json:"status"`
	// Transaction is the purchase or payment it's about.
	Transaction *ExpectedTransaction  `json:"transaction,omitempty"`
	Matches     []ExpectedTransaction `json:"matches"`
	// Suggestion is a posted credit that looks like this one. Nothing is
	// matched until someone confirms it.
	Suggestion *ExpectedTransaction `json:"suggestion,omitempty"`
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
}
