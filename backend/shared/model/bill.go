package model

import "github.com/google/uuid"

// Bill is one payment that is expected on a date. Estimate comes from a
// tracked recurring rule and Billed from the biller; Amount is the better one.
type Bill struct {
	ID        uuid.UUID  `json:"id"`
	RuleID    *uuid.UUID `json:"ruleId,omitempty"`
	Party     string     `json:"party"`
	Account   string     `json:"account,omitempty"`
	AccountID *uuid.UUID `json:"accountId,omitempty"`
	DueDate   string     `json:"dueDate"`
	Amount    float64    `json:"amount"`
	Estimated bool       `json:"estimated"`
	Autopay   bool       `json:"autopay"`
	// Status is upcoming, unconfirmed (due and no payment seen, which doesn't
	// mean unpaid), paid or dismissed.
	Status string `json:"status"`
	// Payment is the transaction that settled it. Paid without one means the
	// user confirmed it.
	Payment *ExpectedTransaction `json:"payment,omitempty"`
	// Suggestion is a debit that could be it but isn't sure enough to match.
	Suggestion *ExpectedTransaction `json:"suggestion,omitempty"`
}

// BillInput is what a person sets on a bill.
type BillInput struct {
	Party   string  `json:"party"`
	Amount  float64 `json:"amount"`
	DueDate string  `json:"dueDate"`
	// Closed is "paid" or "dismissed" when the user settles it by hand.
	Closed string `json:"closed"`
}

// BillNotice is a bill or payment reminder read from a message.
type BillNotice struct {
	Biller  string  `json:"biller"`
	Amount  float64 `json:"amount"`
	DueDate string  `json:"dueDate"` // YYYY-MM-DD
	Autopay bool    `json:"autopay"`
}

// BillSavePayload is the payload of JobTypeBillSave.
type BillSavePayload struct {
	Message ReceivedMessage `json:"message"`
	Bill    BillNotice      `json:"bill"`
}

// RecurringSuggestion is a payee that has been paid every month and that no
// rule covers yet.
type RecurringSuggestion struct {
	PayeeID    uuid.UUID  `json:"payeeId"`
	Payee      string     `json:"payee"`
	AccountID  uuid.UUID  `json:"accountId"`
	Account    string     `json:"account"`
	CategoryID *uuid.UUID `json:"categoryId,omitempty"`
	// Amount is negative, the average of the last three.
	Amount float64 `json:"amount"`
	// Fixed is true when the last three were the same amount.
	Fixed    bool   `json:"fixed"`
	LastDate string `json:"lastDate"`
	NextDate string `json:"nextDate"`
}
