package model

import (
	"encoding/json"
	"reflect"
	"slices"
	"time"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"

	"github.com/google/uuid"
)

type Date string

type TransactionStatus string

const (
	TransactionStatusManual     TransactionStatus = "MANUAL"
	TransactionStatusApproved   TransactionStatus = "APPROVED"
	TransactionStatusUnapproved TransactionStatus = "UNAPPROVED"
	TransactionStatusRejected   TransactionStatus = "REJECTED"
)

// transactionStatusMoves is the review state machine of a transaction the
// pipeline created: the statuses each status may move to. A status missing
// here is final. MANUAL never enters review; APPROVED is final because
// approving teaches the pipeline, which can't be taken back.
//
//	UNAPPROVED ──► APPROVED
//	     │  ▲
//	     ▼  │ (undo)
//	  REJECTED
var transactionStatusMoves = map[TransactionStatus][]TransactionStatus{
	TransactionStatusUnapproved: {TransactionStatusApproved, TransactionStatusRejected},
	TransactionStatusRejected:   {TransactionStatusUnapproved},
}

// Valid reports whether s is a known status.
func (s TransactionStatus) Valid() bool {
	return slices.Contains([]TransactionStatus{
		TransactionStatusManual, TransactionStatusApproved, TransactionStatusUnapproved, TransactionStatusRejected,
	}, s)
}

// CanMoveTo reports whether a transaction in status s may move to next. Staying
// in the same status is not a move.
func (s TransactionStatus) CanMoveTo(next TransactionStatus) bool {
	return slices.Contains(transactionStatusMoves[s], next)
}

// check if date is valid and is in the format YYYY-MM-DD
func (d Date) Valid() error {
	if d == "" {
		return errs.New(errs.CodeInvalidArgument, "date is required")
	}
	if _, err := time.Parse(time.DateOnly, string(d)); err != nil {
		return errs.Wrap(errs.CodeInvalidArgument, "invalid date format", err)
	}
	return nil
}

type Transaction struct {
	ID         uuid.UUID  `json:"id"`
	BudgetID   uuid.UUID  `json:"budgetId"`
	Date       Date       `json:"date"`
	PayeeID    *uuid.UUID `json:"payeeId,omitempty"`
	CategoryID *uuid.UUID `json:"categoryId,omitempty"`
	// CategoryParts splits the payment over several categories; CategoryID is
	// then the largest part's. Saving one with no parts field (nil) keeps the
	// split, and an empty list removes it.
	CategoryParts         CategoryParts     `json:"categoryParts,omitempty"`
	AccountID             *uuid.UUID        `json:"accountId,omitempty"`
	AccountName           *string           `json:"accountName,omitempty"`
	PayeeName             *string           `json:"payeeName,omitempty"`
	CategoryName          *string           `json:"categoryName,omitempty"`
	Note                  string            `json:"note"`
	Amount                float64           `json:"amount"`
	Inflow                float64           `json:"inflow"`
	Outflow               float64           `json:"outflow"`
	Balance               float64           `json:"balance"`
	DedupeHash            *string           `json:"dedupeHash,omitempty"`
	Status                TransactionStatus `json:"status"`
	RawBankText           *string           `json:"-"`
	Summary               *string           `json:"summary,omitempty"`
	TransferAccountID     *uuid.UUID        `json:"transferAccountId,omitempty"`
	TransferTransactionID *uuid.UUID        `json:"transferTransactionId,omitempty"`
	TagIDs                []uuid.UUID       `json:"tagIds"`
	LocationLat           *float64          `json:"locationLat,omitempty"`
	LocationLng           *float64          `json:"locationLng,omitempty"`
	LocationName          *string           `json:"locationName,omitempty"`
	LocationSource        *LocationSource   `json:"locationSource,omitempty"`
	// OccurredAt is the time of day the bank's message gave for the payment:
	// the first source that stated one. Read only, and set by the normalized
	// list; nil for a transaction made by hand. Date stays the day.
	OccurredAt *time.Time `json:"occurredAt,omitempty"`
	Deleted    bool       `json:"deleted"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
	// Version goes up by one on every write to the row. Clients send it back
	// (If-Match) so a save made from an old copy is refused.
	Version int64 `json:"version"`
}

type LocationSource string

const (
	LocationSourceAuto   LocationSource = "auto"
	LocationSourceManual LocationSource = "manual"
)

func (s LocationSource) Valid() bool {
	return s == LocationSourceAuto || s == LocationSourceManual
}

// TransactionLocationReq is the payload for PATCH /transactions/:id/location.
// Nil lat/lng clears the location.
type TransactionLocationReq struct {
	Lat    *float64       `json:"lat"`
	Lng    *float64       `json:"lng"`
	Name   *string        `json:"name,omitempty"`
	Source LocationSource `json:"source"`
}

type TransactionStatusReq struct {
	Status TransactionStatus `json:"status"`
}

type TransactionFilter struct {
	// IDs picks transactions by ID (a link to one transaction).
	IDs         []uuid.UUID
	AccountIDs  []uuid.UUID
	CategoryIDs []uuid.UUID
	PayeeIDs    []uuid.UUID
	TagIDs      []uuid.UUID
	// MinAmount and MaxAmount bound the size, whichever way the money went.
	MinAmount *float64
	MaxAmount *float64
	// MoneyIn picks money that came in, or with false, money that went out.
	MoneyIn *bool
	// NoTransfers leaves out moves between the budget's own accounts.
	NoTransfers bool
	// LargestFirst sorts by size instead of date. It gives one page: a cursor is
	// a place in the dates.
	LargestFirst bool
	StartDate    *string
	EndDate      *string
	Note         *string
	// Search finds words in the note or the payee's name.
	Search       *string
	Status       *TransactionStatus
	SortOrder    string
	Limit        uint64
	GroupBy      *string
	CursorString string
}

// String is for logs. It leaves out what the JSON does: the bank's raw text.
func (t *Transaction) String() string {
	text, _ := json.Marshal(t)
	return string(text)
}

// Compare returns true if the transactions are the same for update purposes
func (t *Transaction) Compare(other *Transaction) bool {
	editable := func(t *Transaction) []any {
		return []any{
			t.ID, t.Date, t.PayeeID, t.CategoryID, t.AccountID, t.Note, t.Amount, t.Status,
			t.LocationLat, t.LocationLng, t.LocationName, t.LocationSource,
		}
	}
	// DeepEqual follows the pointers. The lists are apart: nil and empty are the same.
	return reflect.DeepEqual(editable(t), editable(other)) &&
		slices.Equal(t.CategoryParts, other.CategoryParts) && slices.Equal(t.TagIDs, other.TagIDs)
}
