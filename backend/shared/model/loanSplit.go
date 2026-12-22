package model

import "github.com/google/uuid"

type LoanPart struct {
	AccountID uuid.UUID `json:"accountId"`
	Amount    float64   `json:"amount"`
	Rate      float64   `json:"rate"`
}
type LoanSplit struct {
	// Kind is "terms" (default: rate and EMI from a date), "link" (these loans
	// share one payment) or "removed" (drop the terms on that date).
	Kind           string     `json:"kind,omitempty"`
	Revision       int64      `json:"revision"`
	SourceID       uuid.UUID  `json:"sourceId"`
	EffectiveOn    string     `json:"effectiveOn"`
	PaymentID      *uuid.UUID `json:"paymentId,omitempty"`
	PaymentVersion int64      `json:"paymentVersion,omitempty"`
	Parts          []LoanPart `json:"parts"`
}
type LoanPayment struct {
	ID       uuid.UUID  `json:"id"`
	Version  int64      `json:"version"`
	SourceID uuid.UUID  `json:"sourceId"`
	Date     string     `json:"date"`
	Total    float64    `json:"total"`
	Review   bool       `json:"review"`
	Manual   bool       `json:"manual"`
	Parts    []LoanPart `json:"parts"`
}
type LoanTermRow struct {
	AccountID   uuid.UUID `json:"accountId"`
	EffectiveOn string    `json:"effectiveOn"`
	Amount      float64   `json:"amount"`
	Rate        float64   `json:"rate"`
	Base        bool      `json:"base"` // the loan's first day, edited with its details
}

// LoanBalanceCheck compares the lender's outstanding principal on a date with
// the calculated one.
type LoanBalanceCheck struct {
	AsOf        string  `json:"asOf"`
	Outstanding float64 `json:"outstanding"`
	Calculated  float64 `json:"calculated"`
}
type LoanLinks struct {
	Revision int64         `json:"revision"`
	Terms    []LoanTermRow `json:"terms"`
	Plans    []LoanSplit   `json:"plans"`
	Payments []LoanPayment `json:"payments"`
}
type LoanTerm struct {
	EffectiveOn  string
	Amount, Rate float64
}
