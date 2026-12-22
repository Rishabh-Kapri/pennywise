package model

import "github.com/google/uuid"

// EMIPlan ties a card purchase to the credit that cancelled it and the
// instalments that charge it back.
type EMIPlan struct {
	ID         uuid.UUID           `json:"id"`
	Purchase   ExpectedTransaction `json:"purchase"`
	Months     int                 `json:"months"`
	Instalment float64             `json:"instalment"`
	FirstDate  string              `json:"firstDate"`
	Total      float64             `json:"total"`
	// Paid is what posted instalments add up to. With no credit and none
	// posted, the purchase was budgeted upfront and Paid follows the schedule.
	Paid      float64 `json:"paid"`
	Remaining float64 `json:"remaining"`
	// Credit is the conversion credit someone confirmed.
	Credit *ExpectedTransaction `json:"credit,omitempty"`
	// Status is upfront (the purchase is the spending), converted (the credit
	// cancels it and instalments are the spending) or credit_missing
	// (instalments are posting too, so it may be counted twice).
	Status      string                `json:"status"`
	Instalments []ExpectedTransaction `json:"instalments"`
	// CreditCandidates are credits of the purchase's amount on the same card.
	// One could be a refund, so a person decides.
	CreditCandidates []ExpectedTransaction `json:"creditCandidates"`
}

type EMIPlanInput struct {
	PurchaseID uuid.UUID `json:"purchaseId"`
	Months     int       `json:"months"`
	Instalment float64   `json:"instalment"`
	FirstDate  string    `json:"firstDate"`
}

// PostedEMI is a converted purchase whose statement lines are real entries.
type PostedEMI struct {
	Purchase   float64
	Instalment float64
}
