package model

import "github.com/google/uuid"

type LoanPart struct {
	AccountID uuid.UUID `json:"accountId"`
	Amount    float64   `json:"amount"`
	Rate      float64   `json:"rate"`
}
type LoanSplit struct {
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
type LoanLinks struct {
	Revision int64         `json:"revision"`
	Plans    []LoanSplit   `json:"plans"`
	Payments []LoanPayment `json:"payments"`
}
type LoanTerm struct {
	EffectiveOn  string
	Amount, Rate float64
}
