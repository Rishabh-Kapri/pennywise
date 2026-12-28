package model

import (
	"github.com/google/uuid"
)

// StatementPastChoice is the payee and category a budget gave a statement
// line with the same text before. CategoryID is nil when recent choices disagree.
type StatementPastChoice struct {
	PayeeName  string     `json:"payeeName,omitempty"`
	CategoryID *uuid.UUID `json:"categoryId,omitempty"`
}

// StatementLedgerTxn is the slice of a ledger transaction a reconciliation
// view needs.
type StatementLedgerTxn struct {
	ID           uuid.UUID         `json:"id"`
	Date         string            `json:"date"`
	Amount       float64           `json:"amount"`
	PayeeName    string            `json:"payeeName"`
	CategoryName string            `json:"categoryName,omitempty"`
	Note         string            `json:"note"`
	Status       TransactionStatus `json:"status"`
	// Refs are the references its email/SMS sources stated; a statement row
	// printing one of them is the same payment.
	Refs []string `json:"-"`
}

type StatementMatchKind string

const (
	// StatementMatchExact: same amount, dates within the match window.
	StatementMatchExact StatementMatchKind = "exact"
	// StatementMatchAmountDiffers: close date and similar text, but the amount
	// is off by a small margin (typically FX conversion or a tip).
	StatementMatchAmountDiffers StatementMatchKind = "amount_differs"
)

type StatementMatch struct {
	Row          StatementRow       `json:"row"`
	Transaction  StatementLedgerTxn `json:"transaction"`
	Kind         StatementMatchKind `json:"kind"`
	DateDiffDays int                `json:"dateDiffDays"`
	// Linked: the user paired them (StatementRow.LinkedTransactionIDs).
	// Others are the further transactions linked to the row, such as a
	// booked difference; Kind compares the row with all of them together.
	Linked bool                 `json:"linked,omitempty"`
	Others []StatementLedgerTxn `json:"others,omitempty"`
	// OtherRows are further rows linked to the same transactions: several
	// EMI lines paid by one transaction. Kind and Difference compare all the
	// rows with all the transactions.
	OtherRows []StatementRow `json:"otherRows,omitempty"`
	// Difference is the row's amount minus the linked transactions', for a
	// linked match that doesn't add up yet; 0 otherwise.
	Difference float64 `json:"difference,omitempty"`
}

// StatementBalanceCheck compares the statement's own opening/closing balance
// with the sum of the extracted rows — a missed or misread row shows up here.
type StatementBalanceCheck struct {
	Computed   float64 `json:"computed"`
	Reported   float64 `json:"reported"`
	Difference float64 `json:"difference"`
	OK         bool    `json:"ok"`
}

// StatementFinding is read-only evidence. Delta is the contribution to
// ledger minus statement, in the account's signed currency.
type StatementFinding struct {
	Kind    string              `json:"kind"`
	Entry   StatementLedgerTxn  `json:"entry"`
	Related *StatementLedgerTxn `json:"related,omitempty"`
	Row     *StatementRow       `json:"row,omitempty"`
	Delta   float64             `json:"delta"`
}

type StatementSectionReconciliation struct {
	StatementSection
	// NoRows keeps the section's rows out of the JSON: each is in Matched,
	// Missing or Covered.
	NoRows *struct{} `json:"rows,omitempty"`

	Findings    []StatementFinding `json:"findings,omitempty"`
	Index       int                `json:"index"`
	AccountName string             `json:"accountName,omitempty"`
	// PeriodStart and PeriodEnd are the printed period widened to every row.
	PeriodStart  string                 `json:"periodStart"`
	PeriodEnd    string                 `json:"periodEnd"`
	BalanceCheck *StatementBalanceCheck `json:"balanceCheck,omitempty"`
	// RewardPointsOnRows adds up the points printed against rows; nil when
	// no row printed any.
	RewardPointsOnRows *int                   `json:"rewardPointsOnRows,omitempty"`
	Charges            []StatementChargeTotal `json:"charges,omitempty"`
	// Cashback is what the statement paid back (credits minus reversals);
	// nil when no row is cashback.
	Cashback *StatementChargeTotal `json:"cashback,omitempty"`
	RowCount int                   `json:"rowCount"`
	Matched  []StatementMatch      `json:"matched"`
	// Missing are statement rows with no ledger transaction.
	Missing []StatementRow `json:"missing"`
	// LedgerOnly are ledger transactions inside the statement period that do
	// not appear on it.
	LedgerOnly []StatementLedgerTxn `json:"ledgerOnly"`
	// SetAside are ledger transactions in the period the user said don't
	// belong to this statement (StatementSection.SetAside).
	SetAside []StatementLedgerTxn `json:"setAside"`
	// Covered are EMI instalment rows on a card statement. An EMI bought on
	// a card is usually budgeted as paid in full when it was bought, so its
	// instalments aren't missing transactions.
	Covered []StatementRow `json:"covered"`
}

type StatementReconciliation struct {
	Import   StatementImport                  `json:"import"`
	Sections []StatementSectionReconciliation `json:"sections"`
}
