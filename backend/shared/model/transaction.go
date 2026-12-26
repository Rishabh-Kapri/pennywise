package model

import (
	"fmt"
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
	switch s {
	case TransactionStatusManual, TransactionStatusApproved, TransactionStatusUnapproved, TransactionStatusRejected:
		return true
	}
	return false
}

// CanMoveTo reports whether a transaction in status s may move to next. Staying
// in the same status is not a move.
func (s TransactionStatus) CanMoveTo(next TransactionStatus) bool {
	for _, allowed := range transactionStatusMoves[s] {
		if allowed == next {
			return true
		}
	}
	return false
}

// check if date is valid and is in the format YYYY-MM-DD
func (d Date) Valid() error {
	if d == "" {
		return errs.New(errs.CodeInvalidArgument, "date is required")
	}
	_, err := time.Parse("2006-01-02", string(d))
	if err != nil {
		return errs.Wrap(errs.CodeInvalidArgument, "invalid date format", err)
	}
	return nil
}

func (d Date) String() string {
	return string(d)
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
	Status       *TransactionStatus
	SortOrder    string
	Limit        uint64
	GroupBy      *string
	CursorString string
}

// Helper method to help log the transaction object
func (t *Transaction) String() string {
	return fmt.Sprintf(`Transaction{
    ID: %v,
    BudgetID: %v,
    Date: %q,
    PayeeID: %s,
    CategoryID: %s,
    AccountID: %s,
    AccountName: %s,
    PayeeName: %s,
    CategoryName: %s,
    Note: %q,
    Amount: %.2f,
    Inflow: %.2f,
    Outflow: %.2f,
    Balance: %.2f,
		Status: %s,
		RawBankText: %s,
    TransferAccountID: %s,
    TransferTransactionID: %s,
    Deleted: %t,
    CreatedAt: %v,
    UpdatedAt: %v
}`,
		t.ID, t.BudgetID, t.Date,
		ptrToUUIDString(t.PayeeID), ptrToUUIDString(t.CategoryID), ptrToUUIDString(t.AccountID),
		ptrToString(t.AccountName), ptrToString(t.PayeeName), ptrToString(t.CategoryName),
		t.Note, t.Amount, t.Inflow, t.Outflow, t.Balance, t.Status, ptrToString(t.RawBankText),
		ptrToUUIDString(t.TransferAccountID), ptrToUUIDString(t.TransferTransactionID),
		t.Deleted, t.CreatedAt, t.UpdatedAt)
}

// Compare returns true if the transactions are the same for update purposes
func (t *Transaction) Compare(other *Transaction) bool {
	if t.ID.String() != other.ID.String() {
		return false
	}
	if t.Date != other.Date {
		return false
	}
	if ptrToUUIDString(t.PayeeID) != ptrToUUIDString(other.PayeeID) {
		return false
	}
	if ptrToUUIDString(t.CategoryID) != ptrToUUIDString(other.CategoryID) {
		return false
	}
	if !slices.Equal(t.CategoryParts, other.CategoryParts) {
		return false
	}
	if ptrToUUIDString(t.AccountID) != ptrToUUIDString(other.AccountID) {
		return false
	}
	if t.Note != other.Note {
		return false
	}
	if t.Amount != other.Amount {
		return false
	}
	if t.Status != other.Status {
		return false
	}
	// handle tagIds
	if len(t.TagIDs) != len(other.TagIDs) {
		return false
	}

	// @TODO: handle tagIds
	for i, tagId := range t.TagIDs {
		if tagId != other.TagIDs[i] {
			return false
		}
	}

	if !ptrFloatEqual(t.LocationLat, other.LocationLat) {
		return false
	}
	if !ptrFloatEqual(t.LocationLng, other.LocationLng) {
		return false
	}
	if ptrToString(t.LocationName) != ptrToString(other.LocationName) {
		return false
	}
	if ptrLocationSourceString(t.LocationSource) != ptrLocationSourceString(other.LocationSource) {
		return false
	}

	return true
}

func ptrFloatEqual(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func ptrLocationSourceString(s *LocationSource) string {
	if s == nil {
		return ""
	}
	return string(*s)
}
