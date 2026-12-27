package model

import (
	"time"

	"github.com/google/uuid"
)

// CounterpartyAliasMatch is what a lookup key resolves to.
type CounterpartyAliasMatch struct {
	PayeeName    string
	CategoryID   uuid.UUID
	CategoryName string
	Source       string // learning_source: AliasSourceManual or AliasSourceLearned
}

// Who made a counterparty alias (counterparty_aliases.learning_source).
const (
	AliasSourceManual  = "MANUAL"
	AliasSourceLearned = "AUTO_LEARNED"
)

// SourceMatchQuery looks for a transaction that another channel's message
// already created: same account and signed amount, a source of the other kind
// on the same day. Text is this message's, so a retry finds what it attached.
type SourceMatchQuery struct {
	BudgetID  uuid.UUID
	AccountID uuid.UUID
	Amount    float64
	Kind      string // this message's kind: EMAIL or SMS
	On        time.Time
	Text      string
}

// UnsourcedMatch is a transaction made by hand or from a receipt or statement,
// with no email or SMS behind it.
type UnsourcedMatch struct {
	TransactionID uuid.UUID
	Date          string // YYYY-MM-DD
	PayeeName     string
	Amount        float64
}

// SourceMatchCandidate is a transaction SourceMatchQuery found, and when its
// other-channel message says the payment happened (nil without a time).
type SourceMatchCandidate struct {
	TransactionID uuid.UUID
	PayeeID       *uuid.UUID
	CategoryID    *uuid.UUID
	CreatedAt     time.Time
	OccurredAt    *time.Time
	// Ref is the bank reference the other message gave; blank without one.
	Ref string
	// Kind, PayeeName and Date describe it to a person deciding about it.
	Kind      string // EMAIL or SMS
	PayeeName string
	Date      string // YYYY-MM-DD
}

// PastPaymentQuery asks for a budget's earlier UPI payments (money out) of
// between MinAmount and MaxAmount, dated on or after Since, that a person has
// approved or made.
type PastPaymentQuery struct {
	BudgetID  uuid.UUID
	MinAmount float64 // positive
	MaxAmount float64 // positive
	Since     time.Time
	Limit     int
}

// PastPayment is one transaction PastPaymentQuery found, with what its bank
// text said about who was paid.
type PastPayment struct {
	TransactionID uuid.UUID
	Merchant      string // key form; a UPI source may hold its VPA here
	VPA           string
	PayeeName     string
	CategoryName  string
	Amount        float64 // positive
	OccurredAt    *time.Time
}

// LookupKey is the "CHANNEL | MERCHANT" a transaction's bank text gave.
type LookupKey struct {
	Channel  string
	Merchant string
}

// CounterpartyAliasConfirm is the user saying who a lookup key is.
type CounterpartyAliasConfirm struct {
	BudgetID   uuid.UUID
	Channel    string
	Merchant   string
	PayeeID    uuid.UUID
	CategoryID *uuid.UUID
	// Split: the payment covered several categories, so the payee's known
	// category stands.
	Split bool
}

// CounterpartyAliasLearn is one sighting of a lookup key.
type CounterpartyAliasLearn struct {
	BudgetID   uuid.UUID
	Channel    string
	Merchant   string
	PayeeID    uuid.UUID
	CategoryID *uuid.UUID
}
