package model

import "github.com/google/uuid"

type LoanPart struct {
	AccountID uuid.UUID `json:"accountId"`
	Amount    float64   `json:"amount"`
	Rate      float64   `json:"rate"`
}
type LoanSplit struct {
	// Kind is "terms" (default: rate and EMI from a date), "link" (these loans
	// share one payment), "unlink" (they stop sharing it from that date) or
	// "removed" (drop the terms on that date).
	Kind           string     `json:"kind,omitempty"`
	Revision       int64      `json:"revision"`
	SourceID       uuid.UUID  `json:"sourceId"`
	EffectiveOn    string     `json:"effectiveOn"`
	EndedOn        *string    `json:"endedOn,omitempty"` // read only: the first day after a link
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
type LoanPaymentRef struct {
	ID      uuid.UUID `json:"id"`
	Version int64     `json:"version"`
	Date    string    `json:"date"`
}

// LoanReview is payments of the same amount with one suggested split. Nothing is
// applied until someone confirms it.
type LoanReview struct {
	SourceID uuid.UUID `json:"sourceId"`
	Total    float64   `json:"total"`
	// Reason says why Parts is suggested: "interest" (charged before the first
	// EMI), "rounding", "single" (one loan's EMI), "earlier" (split this way
	// before) or "" for a guess.
	Reason   string           `json:"reason"`
	Parts    []LoanPart       `json:"parts"`
	Payments []LoanPaymentRef `json:"payments"` // oldest first
	// CanContinue: the split can become each loan's EMI from the first payment on.
	CanContinue bool `json:"canContinue"`
}

// LoanDecision is a confirmed review. With Continue, the parts become each
// loan's EMI from the first payment's date instead of a one-off split.
type LoanDecision struct {
	SourceID uuid.UUID        `json:"sourceId"`
	Parts    []LoanPart       `json:"parts"`
	Payments []LoanPaymentRef `json:"payments"`
	Continue bool             `json:"continue"`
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
	// OtherCycle is Calculated with interest counted the other way; see
	// LoanMetadata.InterestByMonth.
	OtherCycle float64 `json:"otherCycle"`
}
type LoanLinks struct {
	Revision int64         `json:"revision"`
	Terms    []LoanTermRow `json:"terms"`
	Plans    []LoanSplit   `json:"plans"`
	Payments []LoanPayment `json:"payments"`
	// Reviews are the payments that match no EMI total, grouped by what they need.
	Reviews []LoanReview `json:"reviews"`
	// Settlements are the loans that are closed.
	Settlements []LoanSettlement `json:"settlements"`
}
type LoanTerm struct {
	EffectiveOn  string
	Amount, Rate float64
}

// LoanPrepaid is money that went to principal on the day it was paid.
type LoanPrepaid struct {
	Date   string
	Amount float64
}

// LoanPosting is one payment recorded against a loan, and how much of it is
// marked as a prepayment.
type LoanPosting struct {
	ID      uuid.UUID `json:"id"`
	Version int64     `json:"version"`
	Date    string    `json:"date"`
	Amount  float64   `json:"amount"`
	Prepaid float64   `json:"prepaid"`
	// Effect is "term" (same EMI, ends sooner) or "emi" (lower EMI, same end).
	Effect  string  `json:"effect,omitempty"`
	EMI     float64 `json:"emi,omitempty"`
	EMIFrom string  `json:"emiFrom,omitempty"`
	// Suggested is how much of an unmarked payment looks extra. Never applied on its own.
	Suggested float64 `json:"suggested"`
}

// LoanPrepayment marks a payment. A nil Amount means all of the loan's share.
type LoanPrepayment struct {
	AccountID uuid.UUID `json:"-"`
	PaymentID uuid.UUID `json:"-"`
	Version   int64     `json:"version"`
	Amount    *float64  `json:"amount"`
	Effect    string    `json:"effect"`
	EMI       float64   `json:"emi"`
	EMIFrom   string    `json:"emiFrom"`
	// Parts splits a combined payment across its linked loans first; Revision
	// is the one they were read at.
	Parts    []LoanPart `json:"parts"`
	Revision int64      `json:"revision"`
}

// LoanQuote is what a prepayment on a date starts from.
type LoanQuote struct {
	Balance float64 `json:"balance"`
	EMI     float64 `json:"emi"`
	Rate    float64 `json:"rate"`
	NextDue string  `json:"nextDue"`
}

// LoanSettlement closes a loan: nothing is owed from SettledOn. Principal,
// Interest and Charges are the lender's; Calculated is Pennywise's balance just
// before that day.
type LoanSettlement struct {
	AccountID  uuid.UUID  `json:"accountId"`
	SettledOn  string     `json:"settledOn"`
	Principal  float64    `json:"principal"`
	Interest   float64    `json:"interest"`
	Charges    float64    `json:"charges"`
	Reference  string     `json:"reference"`
	PaymentID  *uuid.UUID `json:"paymentId,omitempty"`
	Calculated float64    `json:"calculated"`
}
