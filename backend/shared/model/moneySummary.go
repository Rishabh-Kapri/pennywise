package model

import "github.com/google/uuid"

// NamedKind is a kind of thing in a budget that has a name.
type NamedKind string

const (
	NamedAccount  NamedKind = "account"
	NamedGroup    NamedKind = "category_group"
	NamedCategory NamedKind = "category"
	NamedPayee    NamedKind = "payee"
	NamedTag      NamedKind = "tag"
)

// Named is one account, category, payee or tag, for turning names into ids and
// back. Deleted ones are included: old transactions still point at them.
type Named struct {
	Kind NamedKind
	ID   uuid.UUID
	Name string
	// ParentID is a category's group, or the account a transfer payee stands for.
	ParentID *uuid.UUID
	// Type and Bank are an account's.
	Type string
	Bank string
	// Hidden is a hidden category or a closed account.
	Hidden  bool
	System  bool
	Deleted bool
	// Description is what the user puts in a category, in their own words.
	Description string
}

// MoneyFlow picks what a summary adds up.
type MoneyFlow string

const (
	MoneySpending MoneyFlow = "spending"
	MoneyIncome   MoneyFlow = "income"
)

// MoneyGrouping is what a summary has a row for.
type MoneyGrouping string

const (
	GroupByCategory      MoneyGrouping = "category"
	GroupByCategoryGroup MoneyGrouping = "category_group"
	GroupByPayee         MoneyGrouping = "payee"
	GroupByAccount       MoneyGrouping = "account"
	GroupByTag           MoneyGrouping = "tag"
	GroupByMonth         MoneyGrouping = "month"
	// GroupByCategoryMonth has a row for each category in each month.
	GroupByCategoryMonth MoneyGrouping = "category_by_month"
)

// MoneySummaryQuery follows the cash flow report: spending is net of refunds,
// income leaves out opening balances, and neither counts transfers or
// off-budget accounts.
type MoneySummaryQuery struct {
	Flow      MoneyFlow
	GroupBy   MoneyGrouping // empty for one total
	StartDate string        // both inclusive, YYYY-MM-DD
	EndDate   string

	AccountIDs  []uuid.UUID
	CategoryIDs []uuid.UUID
	PayeeIDs    []uuid.UUID
	TagIDs      []uuid.UUID
}

// MoneySummaryRow is one group. Amount is positive for money spent or earned.
type MoneySummaryRow struct {
	// ID is nil for rows without one, such as uncategorized spending.
	ID *uuid.UUID
	// CategoryID is the usual category of a payee, when grouping by payee.
	CategoryID *uuid.UUID
	// Month is set when grouping by month, YYYY-MM.
	Month  string
	Amount float64
	Count  int
}
