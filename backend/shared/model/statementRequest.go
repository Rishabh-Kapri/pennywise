package model

import (
	"slices"

	"github.com/google/uuid"
)

// StatementRowEditReq corrects a row read wrong. Omitted fields stay.
type StatementRowEditReq struct {
	Date *string `json:"date,omitempty"`
	// Time is "HH:MM"; "" removes it.
	Time        *string             `json:"time,omitempty"`
	Description *string             `json:"description,omitempty"`
	Amount      *float64            `json:"amount,omitempty"`
	Direction   *StatementDirection `json:"direction,omitempty"`
}

// StatementSetAsideReq sets a ledger transaction aside from a section's Not
// on statement list, or puts it back.
type StatementSetAsideReq struct {
	SetAside bool `json:"setAside"`
}

// StatementSectionAccountReq maps a section to a ledger account (nil clears).
type StatementSectionAccountReq struct {
	AccountID *uuid.UUID `json:"accountId"`
}

type StatementCreateItem struct {
	RowID string `json:"rowId"`
	// PayeeID wins over PayeeName. With neither, the row's suggested payee is
	// used; a name without an existing payee creates one.
	PayeeID    *uuid.UUID `json:"payeeId,omitempty"`
	PayeeName  string     `json:"payeeName,omitempty"`
	CategoryID *uuid.UUID `json:"categoryId,omitempty"`
	// Note is the new transaction's memo; empty leaves it blank.
	Note string `json:"note,omitempty"`
}

type StatementCreateReq struct {
	Items []StatementCreateItem `json:"items"`
}

// StatementLinkReq adds ledger transactions to a statement row's links: one
// payment split over several transactions, or several payments in one row.
// TransactionID is the single-transaction form older clients send.
type StatementLinkReq struct {
	TransactionIDs []uuid.UUID `json:"transactionIds"`
	TransactionID  uuid.UUID   `json:"transactionId"`
}

// IDs is the request's transactions, in order, without nil or repeats.
func (r StatementLinkReq) IDs() []uuid.UUID {
	var ids []uuid.UUID
	for _, id := range append(r.TransactionIDs, r.TransactionID) {
		if id != uuid.Nil && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// StatementLinksReq links rows and transactions together: every row gets
// every transaction. One transaction paying several EMI lines, or one row
// paid in parts.
type StatementLinksReq struct {
	RowIDs         []string    `json:"rowIds"`
	TransactionIDs []uuid.UUID `json:"transactionIds"`
}

// StatementRowEMIReq says whether a row is part of an already-paid EMI; null
// takes back the user's word and leaves it to the row's text.
type StatementRowEMIReq struct {
	EMI *bool `json:"emi"`
}

// StatementDifferenceReq books what a linked row's transactions are short of
// the row as its own transaction on the section's account.
type StatementDifferenceReq struct {
	PayeeID    *uuid.UUID `json:"payeeId,omitempty"`
	PayeeName  string     `json:"payeeName,omitempty"`
	CategoryID *uuid.UUID `json:"categoryId,omitempty"`
}

type StatementCreateFailure struct {
	RowID string `json:"rowId"`
	Error string `json:"error"`
}

type StatementCreateResult struct {
	Created []uuid.UUID              `json:"created"`
	Skipped []string                 `json:"skipped"`
	Failed  []StatementCreateFailure `json:"failed"`
}
