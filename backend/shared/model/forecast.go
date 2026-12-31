package model

import "github.com/google/uuid"

// PlanItem is money that is expected to move on a date. Once the bank's entry
// arrives, the item is gone. Only a posted one is a transaction already: one
// entered with a date still to come.
type PlanItem struct {
	Date      string    `json:"date"`
	AccountID uuid.UUID `json:"accountId"`
	// ToAccountID is where a transfer lands.
	ToAccountID *uuid.UUID `json:"toAccountId,omitempty"`
	CategoryID  *uuid.UUID `json:"categoryId,omitempty"`
	Name        string     `json:"name"`
	// Amount is negative when it leaves the account.
	Amount float64 `json:"amount"`
	// Kind is bill, rule, card, loan, emi, income, owed, posted or whatif.
	Kind string `json:"kind"`
	// Estimated: the amount or date comes from the past, not from a bill.
	Estimated bool `json:"estimated,omitempty"`
	// Late: due already, with no payment seen. It counts as leaving today.
	Late bool `json:"late,omitempty"`
	// Assumed: nothing says which account pays, so the main one does.
	Assumed bool `json:"assumed,omitempty"`
	// BillID is set on a one-off payment someone planned by hand.
	BillID *uuid.UUID `json:"billId,omitempty"`
}

// ForecastBase is what a projection starts from, besides bills, cards and rules.
type ForecastBase struct {
	Minimums map[uuid.UUID]float64 `json:"minimums"`
	// Main is the account that pays when nothing says which one does.
	Main *uuid.UUID `json:"main"`
	// Transfers maps a transfer payee to its account.
	Transfers map[uuid.UUID]uuid.UUID `json:"transfers"`
	// CardPayers is the account each card was last paid from.
	CardPayers map[uuid.UUID]uuid.UUID `json:"cardPayers"`
	// Closings are the closing days of each card's newest statement.
	Closings map[uuid.UUID]string `json:"closings"`
	// Everyday is spending per day, by account, that nothing else tracks.
	Everyday   map[uuid.UUID]float64 `json:"everyday"`
	Income     []UsualIncome         `json:"income"`
	Loans      []LoanDue             `json:"loans"`
	Categories []PlanCategory        `json:"categories"`
	// ReadyToAssign is what can be assigned now.
	ReadyToAssign float64 `json:"readyToAssign"`
	// OwedAccounts are the accounts expected payments started from.
	OwedAccounts map[uuid.UUID]uuid.UUID `json:"owedAccounts"`
	// Later is everything already entered with a date after today, however far
	// ahead. Account.Balance has it in, so today's balance is without it.
	Later []LaterEntry `json:"later"`
}

// LaterEntry is a transaction dated after today, or one part of a split one.
type LaterEntry struct {
	ID         uuid.UUID  `json:"id"`
	AccountID  uuid.UUID  `json:"accountId"`
	PayeeID    *uuid.UUID `json:"payeeId"`
	CategoryID *uuid.UUID `json:"categoryId"`
	// TransferAccountID and TransferID are a transfer's other account and entry.
	TransferAccountID *uuid.UUID `json:"transferAccountId"`
	TransferID        *uuid.UUID `json:"transferId"`
	Date              string     `json:"date"`
	Name              string     `json:"name"`
	Amount            float64    `json:"amount"`
	// Total is the whole transaction's amount.
	Total float64 `json:"total"`
	// Settles: a bill is already paid by it.
	Settles bool `json:"settles"`
}

// UsualIncome is a payee that has paid in every month lately, with no rule.
type UsualIncome struct {
	PayeeID   uuid.UUID `json:"payeeId"`
	Name      string    `json:"name"`
	AccountID uuid.UUID `json:"accountId"`
	Amount    float64   `json:"amount"`
	LastDate  string    `json:"lastDate"`
}

// LoanDue is a loan's EMI from the day after its last payment on.
type LoanDue struct {
	AccountID uuid.UUID  `json:"accountId"`
	Name      string     `json:"name"`
	PayerID   *uuid.UUID `json:"payerId"`
	// SourceID is the loan account that takes the payment for several linked loans.
	SourceID   *uuid.UUID `json:"sourceId"`
	CategoryID *uuid.UUID `json:"categoryId"`
	LastDate   string     `json:"lastDate"`
	Terms      []struct {
		From   string  `json:"from"`
		Amount float64 `json:"amount"`
	} `json:"terms"`
}

// PlanCategory is a category as the coming months see it.
type PlanCategory struct {
	ID        uuid.UUID     `json:"id"`
	Name      string        `json:"name"`
	Group     string        `json:"group"`
	Goal      *CategoryGoal `json:"goal"`
	Available float64       `json:"available"`
	// Budgeted is this month's assignment, and Pace a month's over the last three.
	Budgeted float64 `json:"budgeted"`
	Pace     float64 `json:"pace"`
	// Received is what came straight into a savings target's category this month.
	Received float64 `json:"received"`
	// Usual is what a month normally spends here, over the last three.
	Usual float64 `json:"usual"`
	// Invested is the part of Usual that moved to the user's own tracked assets.
	Invested float64 `json:"invested"`
	// Assigned is what coming months already have, by month.
	Assigned map[string]float64 `json:"assigned"`
}

type Forecast struct {
	From     string            `json:"from"`
	Until    string            `json:"until"`
	Accounts []AccountForecast `json:"accounts"`
	Items    []PlanItem        `json:"items"`
	Idle     IdleCash          `json:"idle"`
	// EverydayPerDay is what usual spending takes a day; Everyday says whether
	// the balances allow for it.
	EverydayPerDay float64 `json:"everydayPerDay"`
	Everyday       bool    `json:"everyday"`
	// Notes say what isn't in here.
	Notes []string `json:"notes"`
}

type AccountForecast struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Balance float64   `json:"balance"`
	Minimum float64   `json:"minimum"`
	// Balances are at the end of each day, from today.
	Balances []float64  `json:"balances"`
	Lowest   float64    `json:"lowest"`
	LowestOn string     `json:"lowestOn"`
	Short    *Shortfall `json:"short,omitempty"`
}

// Shortfall is the first day an account ends below its minimum.
type Shortfall struct {
	Date string `json:"date"`
	// Balance is that day's, and Amount what's missing at the worst point
	// before the next income, or in the whole period when none comes.
	Balance float64 `json:"balance"`
	Amount  float64 `json:"amount"`
	// NextIncome is the first money in after that day.
	NextIncome string        `json:"nextIncome,omitempty"`
	Items      []PlanItem    `json:"items"`
	Transfer   *TransferIdea `json:"transfer,omitempty"`
}

// TransferIdea is a move that would keep an account above its minimum without
// taking the other one below its own. Nothing moves until a person does it.
type TransferIdea struct {
	FromID uuid.UUID `json:"fromId"`
	From   string    `json:"from"`
	Amount float64   `json:"amount"`
	By     string    `json:"by"`
}

// IdleCash is Spare (what every account keeps above its minimum all along)
// less Reserved (assigned to categories and not already counted as leaving)
// and Due (what short accounts and cards with no due date still need).
type IdleCash struct {
	Spare    float64 `json:"spare"`
	Reserved float64 `json:"reserved"`
	Due      float64 `json:"due"`
	Amount   float64 `json:"amount"`
}

// MonthPreview is a coming month. Income is only expected, so it stays apart
// from what is assigned.
type MonthPreview struct {
	Month    string  `json:"month"`
	Income   float64 `json:"income"`
	Assigned float64 `json:"assigned"`
	Needed   float64 `json:"needed"`
	// ToAssign is what the month still needs from that income.
	ToAssign float64       `json:"toAssign"`
	Lines    []PreviewLine `json:"lines"`
}

type PreviewLine struct {
	ID       *uuid.UUID `json:"id,omitempty"`
	Name     string     `json:"name"`
	Needed   float64    `json:"needed"`
	Assigned float64    `json:"assigned"`
	// Overspent is the part of Needed that makes good what was overspent, once.
	Overspent float64 `json:"overspent,omitempty"`
	// Why is target, commitment or usual: where the rest of Needed comes from.
	Why string `json:"why"`
}

type MonthPreviews struct {
	ReadyToAssign float64        `json:"readyToAssign"`
	Months        []MonthPreview `json:"months"`
}
