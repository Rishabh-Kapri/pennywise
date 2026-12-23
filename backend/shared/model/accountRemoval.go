package model

import (
	"github.com/google/uuid"
)

// AccountUsage says what stands between an account and its deletion.
type AccountUsage struct {
	Name string `json:"name"`
	// CanDelete is true when nothing in InUse remains.
	CanDelete bool         `json:"canDelete"`
	InUse     []AccountUse `json:"inUse"`
	// Removes is the account's own setup that goes with it.
	Removes AccountSetup `json:"removes"`
}

// AccountUse is one kind of record that uses the account, newest few first.
type AccountUse struct {
	// Kind is transactions, transfers, recurring, statements, linkedLoans or goals.
	Kind  string           `json:"kind"`
	Count int              `json:"count"`
	Items []AccountUseItem `json:"items"`
}

type AccountUseItem struct {
	ID     uuid.UUID `json:"id"`
	Label  string    `json:"label"`
	Date   string    `json:"date,omitempty"`
	Amount *float64  `json:"amount,omitempty"`
}

type AccountSetup struct {
	// OpeningBalance leaves Ready to Assign with the account.
	OpeningBalance    float64 `json:"openingBalance"`
	LoanDetails       bool    `json:"loanDetails"`
	StatementPassword bool    `json:"statementPassword"`
	PayeeRules        int     `json:"payeeRules"`
	// AssetValues is how many dated values leave net worth with it.
	AssetValues int `json:"assetValues"`
}
