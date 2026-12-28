package model

import (
	"github.com/google/uuid"
)

// Statement reconciliation: a bank or card statement PDF is turned into
// extracted rows (cipher, LLM) and compared against the ledger (API,
// deterministic). Nothing on the ledger is marked by a reconciliation — the
// comparison is recomputed on every read, so creating a missing transaction
// simply turns its row into a match.

type StatementDirection string

const (
	// StatementDebit is money leaving the account holder: a purchase on a
	// card, a withdrawal from a bank account.
	StatementDebit StatementDirection = "debit"
	// StatementCredit is money reaching the account holder: a deposit, a card
	// payment or refund.
	StatementCredit StatementDirection = "credit"
)

func (d StatementDirection) Valid() bool {
	return d == StatementDebit || d == StatementCredit
}

// StatementRow is one transaction line printed on a statement.
type StatementRow struct {
	// ID is assigned by the API once a row is accepted ("<section>-<n>") and is
	// what the create-missing request refers to.
	ID   string `json:"id"`
	Date string `json:"date"`
	// Time is the clock time printed with the date, "HH:MM" in 24 hours and
	// the bank's zone (narration.BankZone); "" when the row printed none.
	Time        string `json:"time,omitempty"`
	Description string `json:"description"`
	// Payee is the model's cleaned merchant/counterparty name, used as the
	// default payee when the row is created as a transaction.
	Payee     string             `json:"payee"`
	Amount    float64            `json:"amount"`
	Direction StatementDirection `json:"direction"`
	Balance   *float64           `json:"balance,omitempty"`
	Reference string             `json:"reference,omitempty"`
	Page      int                `json:"page,omitempty"`
	// Line is the row's record in a CSV export, 1-based: the file's lines
	// with empty ones skipped (as encoding/csv reads them), so a viewer can
	// point at it. 0 for a PDF.
	Line int `json:"line,omitempty"`
	// DirectionCorrected is set when the running balance contradicted the
	// model's debit/credit call and the API flipped it.
	DirectionCorrected bool `json:"directionCorrected,omitempty"`
	// RewardPoints is what a card statement printed for this row (negative
	// for a reversal); nil when it printed nothing.
	RewardPoints *int `json:"rewardPoints,omitempty"`
	// LinkedTransactionIDs are ledger transactions the user paired with this
	// row by hand, which matching then takes before anything else: the
	// payment first, then any difference booked to make up the amount (a
	// card credited 3,900 for a 3,882 transfer plus 18 of cashback).
	LinkedTransactionIDs []uuid.UUID `json:"linkedTransactionIds,omitempty"`

	// Read from the narration by the API when the rows are saved
	// (narration.ParseStatementRow). Description is then the cleaned text and
	// RawDescription what the statement printed, when they differ.
	RawDescription string `json:"rawDescription,omitempty"`
	Channel        string `json:"channel,omitempty"`  // UPI, CARD, NEFT, IMPS, NACH
	Merchant       string `json:"merchant,omitempty"` // key form, upper case
	VPA            string `json:"vpa,omitempty"`
	// ValueDate is the printed value date; ValueDateMismatch is set when it
	// is more than statementValueDateSlackDays from Date.
	ValueDate         string `json:"valueDate,omitempty"`
	ValueDateMismatch bool   `json:"valueDateMismatch,omitempty"`

	// ChargeKind is set for a bank's own charge: one of the StatementCharge*
	// kinds. Empty for an ordinary transaction.
	ChargeKind string `json:"chargeKind,omitempty"`
	// EMI is set for a card EMI line (an instalment, its principal or its
	// interest).
	EMI *StatementEMILine `json:"emi,omitempty"`
	// EMIOverride is the user's word on whether the row is part of an EMI the
	// budget already paid for, over what the text suggested: false moves a
	// row read as an instalment back to matching, true sets one aside.
	EMIOverride *bool `json:"emiOverride,omitempty"`
	// SuggestedCategoryID is a category for a missing row: what the budget
	// used for this text on an earlier statement, else for a charge one
	// picked by name from the budget's categories. Filled on read, not stored.
	SuggestedCategoryID *uuid.UUID `json:"suggestedCategoryId,omitempty"`
	// SuggestedPayeeName is the payee the budget used for this text on an
	// earlier statement (StatementPastChoice). Filled on read, not stored.
	SuggestedPayeeName string `json:"suggestedPayeeName,omitempty"`
	// Edited holds what the statement printed before the user corrected the
	// row (a misread amount or date); nil when it was never edited.
	Edited *StatementRowOriginal `json:"edited,omitempty"`
}

// StatementRowOriginal is a row's values as read, kept when the user edits it.
type StatementRowOriginal struct {
	Date        string             `json:"date"`
	Time        string             `json:"time,omitempty"`
	Description string             `json:"description"`
	Amount      float64            `json:"amount"`
	Direction   StatementDirection `json:"direction"`
}

// Kinds of bank charges a statement row can be.
const (
	StatementChargeTax      = "tax"      // GST/IGST/CGST/SGST on a fee or interest
	StatementChargeInterest = "interest" // finance charges, EMI interest
	StatementChargeFee      = "fee"      // annual, late, over-limit, cash, markup fees
)

// StatementEMILine says which EMI a row belongs to and which part it is.
type StatementEMILine struct {
	// Part is "instalment" (principal and interest together), "principal"
	// or "interest".
	Part   string `json:"part"`
	Number int    `json:"number,omitempty"` // 3 in "EMI 3/12"
	Of     int    `json:"of,omitempty"`     // 12 in "EMI 3/12"
}

// StatementEMIPlan is one row of a card statement's EMI table.
type StatementEMIPlan struct {
	Description     string   `json:"description"`
	BookedOn        string   `json:"bookedOn,omitempty"` // YYYY-MM-DD
	Principal       *float64 `json:"principal,omitempty"`
	MonthlyAmount   *float64 `json:"monthlyAmount,omitempty"`
	InterestRate    *float64 `json:"interestRate,omitempty"` // percent a year
	TenureMonths    *int     `json:"tenureMonths,omitempty"`
	RemainingMonths *int     `json:"remainingMonths,omitempty"`
	Outstanding     *float64 `json:"outstanding,omitempty"` // principal left
}

// StatementChargeTotal adds up one kind of charge on a statement.
type StatementChargeTotal struct {
	Kind   string  `json:"kind"`
	Amount float64 `json:"amount"` // charged minus reversed
	Count  int     `json:"count"`
}

// SignedAmount is the row in ledger convention: inflows positive.
func (r StatementRow) SignedAmount() float64 {
	if r.Direction == StatementCredit {
		return r.Amount
	}
	return -r.Amount
}

// Statement kinds, as read from the statement's first page.
const (
	StatementKindCard = "card"
	StatementKindBank = "bank"
)

// StatementRewards is a card statement's reward points summary.
type StatementRewards struct {
	Opening  *int `json:"opening,omitempty"`
	Earned   *int `json:"earned,omitempty"`
	Redeemed *int `json:"redeemed,omitempty"`
	Expired  *int `json:"expired,omitempty"`
	Closing  *int `json:"closing,omitempty"`
}

// StatementSection is one account's block within a statement. A consolidated
// statement has several; most have one.
type StatementSection struct {
	AccountLabel string `json:"accountLabel"`
	// AccountNumber is as printed, usually masked ("XXXX XXXX XXXX 1234");
	// its last four digits pick the Pennywise account (accounts.suffix).
	AccountNumber string `json:"accountNumber"`
	// Kind is StatementKindCard or StatementKindBank; empty when the
	// statement didn't make it clear.
	Kind           string   `json:"kind,omitempty"`
	Currency       string   `json:"currency,omitempty"`
	PeriodStart    *string  `json:"periodStart,omitempty"`
	PeriodEnd      *string  `json:"periodEnd,omitempty"`
	StatementDate  *string  `json:"statementDate,omitempty"`
	OpeningBalance *float64 `json:"openingBalance,omitempty"`
	ClosingBalance *float64 `json:"closingBalance,omitempty"`
	// Card statements only.
	DueDate     *string            `json:"dueDate,omitempty"`
	TotalDue    *float64           `json:"totalDue,omitempty"`
	MinimumDue  *float64           `json:"minimumDue,omitempty"`
	CreditLimit *float64           `json:"creditLimit,omitempty"`
	Rewards     *StatementRewards  `json:"rewards,omitempty"`
	EMIPlans    []StatementEMIPlan `json:"emiPlans,omitempty"`
	Rows        []StatementRow     `json:"rows"`
	// AccountID is the Pennywise account this section reconciles against:
	// auto-mapped from the account number's last digits, or chosen by the user.
	AccountID *uuid.UUID `json:"accountId,omitempty"`
	// SetAside are ledger transactions the user said aren't on this
	// statement (another month's, or filed under the wrong account), so they
	// stop showing as Not on statement.
	SetAside []uuid.UUID `json:"setAside,omitempty"`
}

// StatementSectionSummary is a StatementSection without its rows. Its JSON
// names are the section's, so it decodes from a stored section.
type StatementSectionSummary struct {
	AccountLabel   string     `json:"accountLabel"`
	AccountNumber  string     `json:"accountNumber"`
	Kind           string     `json:"kind,omitempty"`
	Currency       string     `json:"currency,omitempty"`
	PeriodStart    *string    `json:"periodStart,omitempty"`
	PeriodEnd      *string    `json:"periodEnd,omitempty"`
	StatementDate  *string    `json:"statementDate,omitempty"`
	ClosingBalance *float64   `json:"closingBalance,omitempty"`
	DueDate        *string    `json:"dueDate,omitempty"`
	TotalDue       *float64   `json:"totalDue,omitempty"`
	MinimumDue     *float64   `json:"minimumDue,omitempty"`
	AccountID      *uuid.UUID `json:"accountId,omitempty"`
}
