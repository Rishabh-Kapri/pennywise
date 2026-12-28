package model

import (
	"time"

	"github.com/google/uuid"
)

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
	// Connection is the account, consumer or policy number on the bill, which
	// tells two bills from one company apart.
	Connection string `json:"connection,omitempty"`
	// Problem is why it waits for a person, in words for them. Amount may then
	// be 0 and DueDate blank.
	Problem string `json:"problem,omitempty"`
	// FromMessage is true when the message it was read from can be asked for.
	FromMessage bool `json:"fromMessage,omitempty"`
	// Files are its saved PDFs that the caller may open.
	Files []BillFile `json:"files,omitempty"`
	// ArrivedOn is when the biller's amount came in from a message.
	ArrivedOn string `json:"arrivedOn,omitempty"`
	// Status is upcoming, unconfirmed (due and no payment seen, which doesn't
	// mean unpaid), paid or dismissed.
	Status string `json:"status"`
	// Payment is the transaction that settled it. Paid without one means the
	// user confirmed it.
	Payment *ExpectedTransaction `json:"payment,omitempty"`
	// Suggestion is a debit that could be it but isn't sure enough to match.
	Suggestion *ExpectedTransaction `json:"suggestion,omitempty"`
}

// CardDue is what a card's newest statement asks for, apart from what has
// been spent on the card since.
type CardDue struct {
	StatementID uuid.UUID `json:"statementId"`
	AccountID   uuid.UUID `json:"accountId"`
	Card        string    `json:"card"`
	DueDate     string    `json:"dueDate"`
	Total       float64   `json:"total"`
	Minimum     *float64  `json:"minimum,omitempty"`
	Paid        float64   `json:"paid"`
	Remaining   float64   `json:"remaining"`
	// NewSpending is what went on the card after the statement closed. It
	// belongs to the next one.
	NewSpending float64 `json:"newSpending"`
	// Status is due, unconfirmed (past due with something left) or paid.
	Status string `json:"status"`
	// Confirmed is true when the user said it's settled.
	Confirmed bool `json:"confirmed,omitempty"`
}

// BillInput is what a person sets on a bill.
type BillInput struct {
	Party   string  `json:"party"`
	Amount  float64 `json:"amount"`
	DueDate string  `json:"dueDate"`
	// AccountID is the account that will pay it. Leaving it out keeps the one it has.
	AccountID *uuid.UUID `json:"accountId"`
	// Closed is "paid" or "dismissed" when the user settles it by hand.
	Closed string `json:"closed"`
}

// BillNotice is a bill or payment reminder read from a message or its PDF.
type BillNotice struct {
	Biller  string  `json:"biller"`
	Amount  float64 `json:"amount"`
	DueDate string  `json:"dueDate"` // YYYY-MM-DD
	Autopay bool    `json:"autopay"`
	// Connection is the customer's number with the biller. Blank when unknown.
	Connection string `json:"connection,omitempty"`
	// Problem is why a person has to look at it. Without one, the biller,
	// amount and due date are all there.
	Problem string `json:"problem,omitempty"`
	// SourceKey names the message it came from.
	SourceKey string `json:"-"`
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

// BillMessage is the message a bill was read from, for a person to check it.
type BillMessage struct {
	Sender     string    `json:"sender"`
	Subject    string    `json:"subject,omitempty"`
	Text       string    `json:"text"`
	ReceivedAt time.Time `json:"receivedAt"`
	// Files are the names of its PDFs, in the order they are asked for.
	Files []string `json:"files"`
}

// MaxBillPDFs is how many PDFs of one email are read and kept.
const MaxBillPDFs = 3

// BillFile is the saved PDF of an emailed bill.
type BillFile struct {
	ID       uuid.UUID `json:"id"`
	FileName string    `json:"fileName"`
	Size     int64     `json:"size"`
	// Mailbox decides who may open it. SourceKey and Position say which of a
	// message's PDFs it is.
	Mailbox     string `json:"mailbox,omitempty"`
	SourceKey   string `json:"sourceKey,omitempty"`
	Position    int    `json:"position,omitempty"`
	StoragePath string `json:"storagePath,omitempty"`
}
