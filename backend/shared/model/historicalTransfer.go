package model

import "github.com/google/uuid"

type HistoricalTransferEntry struct {
	ID       uuid.UUID `json:"id"`
	Version  int64     `json:"version"`
	Account  string    `json:"account"`
	Date     string    `json:"date"`
	Payee    string    `json:"payee"`
	Category string    `json:"category"`
}

type HistoricalTransfer struct {
	Debit          HistoricalTransferEntry `json:"debit"`
	Credit         HistoricalTransferEntry `json:"credit"`
	Amount         string                  `json:"amount"`
	TimeMatch      bool                    `json:"timeMatch"`
	AccountMatch   bool                    `json:"accountMatch"`
	Ambiguous      bool                    `json:"ambiguous"`
	ReferenceMatch bool                    `json:"referenceMatch"`
}
