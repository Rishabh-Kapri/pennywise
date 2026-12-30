package model

import "github.com/google/uuid"

// PlanGoal is an outcome someone wants, as they set it up.
type PlanGoal struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// Description is the user's own words, never sent to an agent. Nil in a
	// save leaves it as it is.
	Description *string `json:"description,omitempty"`
	// Kind is emergency, loan or spend.
	Kind string `json:"kind"`
	// Deadline is a YYYY-MM, or empty when there's none.
	Deadline string `json:"deadline,omitempty"`
	// Amount is the total to reach. An emergency fund without one covers Months
	// of expenses instead, and a loan goal has none.
	Amount float64 `json:"amount,omitempty"`
	// Accounts hold its money, each for this goal only. Nil in a save leaves
	// them as they are, for apps from before goals had accounts.
	Accounts []GoalAccount `json:"accounts"`
	// Months of expenses an emergency fund covers, and which: usual or essentials.
	Months int    `json:"months,omitempty"`
	Scope  string `json:"scope,omitempty"`
	// Expenses are the categories that count as essentials.
	Expenses   []uuid.UUID `json:"expenses"`
	LoanID     *uuid.UUID  `json:"loanId,omitempty"`
	StartMonth string      `json:"startMonth,omitempty"`
	// CameFrom is read only: the category money last moved to its accounts from.
	CameFrom *uuid.UUID `json:"cameFrom,omitempty"`
	// Funds are the categories money for it is set aside in.
	Funds []GoalFund `json:"funds"`
}

type GoalFund struct {
	CategoryID uuid.UUID `json:"categoryId"`
	// Target is this category's part of a spend goal, when it was divided up.
	Target float64 `json:"target,omitempty"`
	// The rest is read only. Spent is what left the category since StartMonth,
	// apart from moves to and from the goal's own accounts.
	Spent float64 `json:"spent"`
	// Moving is on its way to the goal's own accounts later this month. It's off
	// Available already and not in the account yet.
	Moving    float64 `json:"moving,omitempty"`
	Name      string  `json:"name,omitempty"`
	Available float64 `json:"available"`
}

// GoalAccount is an account that holds a goal's money. Only AccountID is set
// by a person.
type GoalAccount struct {
	AccountID uuid.UUID `json:"accountId"`
	Name      string    `json:"name,omitempty"`
	Balance   float64   `json:"balance"`
	// Moved is the net money that came in this month so far and Pace a month's over
	// the last three, apart from moves between the goal's own accounts.
	Moved float64 `json:"moved"`
	Pace  float64 `json:"pace"`
}

// GoalProgress is a goal next to today's money.
type GoalProgress struct {
	PlanGoal
	Target float64 `json:"target"`
	// Saved is in the goal's accounts and categories; Spent has gone out for it.
	Saved float64 `json:"saved"`
	// CategoriesCount is false when an account inside the budget holds the
	// money: what its categories have available is that same money.
	CategoriesCount bool    `json:"categoriesCount"`
	Spent           float64 `json:"spent"`
	Remaining       float64 `json:"remaining"`
	// Monthly is what each month until the deadline has to add, and Planned
	// what the categories' targets or recent assignments add now.
	Monthly float64 `json:"monthly"`
	Planned float64 `json:"planned"`
	// Projected is the month it's reached at the planned pace. Empty: never.
	Projected string `json:"projected,omitempty"`
	OnTrack   bool   `json:"onTrack"`
	Done      bool   `json:"done"`
	// Added is what this month has put in so far.
	Added float64 `json:"added"`
	// Suggested is an amount to set aside each month, when no category is linked
	// to give a target to. CameFrom is the likeliest one.
	Suggested float64 `json:"suggested,omitempty"`
	// Baseline is a month of the expenses an emergency fund covers, and
	// Covered how many of them are saved.
	Baseline float64 `json:"baseline,omitempty"`
	Covered  float64 `json:"covered,omitempty"`
	// Changes are the category targets that would get it there. Nothing is
	// changed until someone approves them.
	Changes []TargetChange `json:"changes"`
}

type TargetChange struct {
	CategoryID uuid.UUID     `json:"categoryId"`
	Name       string        `json:"name"`
	From       *CategoryGoal `json:"from,omitempty"`
	To         CategoryGoal  `json:"to"`
}

// GoalOptions is what setting up a goal chooses from.
type GoalOptions struct {
	Accounts   []GoalAccountOption `json:"accounts"`
	Categories []GoalCategory      `json:"categories"`
	Loans      []LoanOutlook       `json:"loans"`
	// LoanPayments are EMIs no category's spending includes yet.
	LoanPayments float64 `json:"loanPayments"`
}

type GoalCategory struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Group     string    `json:"group"`
	Available float64   `json:"available"`
	Usual     float64   `json:"usual"`
	// GoalID and Goal are the goal it is already part of.
	GoalID *uuid.UUID `json:"goalId,omitempty"`
	Goal   string     `json:"goal,omitempty"`
}

type GoalAccountOption struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Balance float64   `json:"balance"`
	// InBudget: its money is what the budget's categories hold.
	InBudget bool       `json:"inBudget"`
	GoalID   *uuid.UUID `json:"goalId,omitempty"`
	Goal     string     `json:"goal,omitempty"`
}

// LoanOutlook is when a loan ends if nothing changes.
type LoanOutlook struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Balance float64   `json:"balance"`
	EMI     float64   `json:"emi"`
	Payoff  string    `json:"payoff,omitempty"`
}

type Goals struct {
	Goals []GoalProgress `json:"goals"`
	// Asks is what all goals need next month and Leaves what expected income
	// leaves after everything else.
	Asks   float64 `json:"asks"`
	Leaves float64 `json:"leaves"`
}
