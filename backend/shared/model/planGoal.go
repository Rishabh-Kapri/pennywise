package model

import "github.com/google/uuid"

// PlanGoal is an outcome someone wants, as they set it up.
type PlanGoal struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// Kind is emergency, loan or spend.
	Kind string `json:"kind"`
	// Deadline is a YYYY-MM, or empty when there's none.
	Deadline string `json:"deadline,omitempty"`
	// Months of expenses an emergency fund covers, and which: usual or essentials.
	Months int    `json:"months,omitempty"`
	Scope  string `json:"scope,omitempty"`
	// Expenses are the categories that count as essentials.
	Expenses   []uuid.UUID `json:"expenses"`
	LoanID     *uuid.UUID  `json:"loanId,omitempty"`
	StartMonth string      `json:"startMonth,omitempty"`
	// Funds are the categories that hold its money.
	Funds []GoalFund `json:"funds"`
}

type GoalFund struct {
	CategoryID uuid.UUID `json:"categoryId"`
	// Target is this category's part of a spend goal.
	Target float64 `json:"target,omitempty"`
	// Spent is read only: what left the category since StartMonth.
	Spent float64 `json:"spent"`
}

// GoalProgress is a goal next to today's money.
type GoalProgress struct {
	PlanGoal
	Target float64 `json:"target"`
	// Saved is available in the goal's categories; Spent has gone out for it.
	Saved     float64 `json:"saved"`
	Spent     float64 `json:"spent"`
	Remaining float64 `json:"remaining"`
	// Monthly is what each month until the deadline has to add, and Planned
	// what the categories' targets or recent assignments add now.
	Monthly float64 `json:"monthly"`
	Planned float64 `json:"planned"`
	// Projected is the month it's reached at the planned pace. Empty: never.
	Projected string `json:"projected,omitempty"`
	OnTrack   bool   `json:"onTrack"`
	Done      bool   `json:"done"`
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
	Categories []GoalCategory `json:"categories"`
	Loans      []LoanOutlook  `json:"loans"`
	// LoanPayments are EMIs no category's spending includes yet.
	LoanPayments float64 `json:"loanPayments"`
}

type GoalCategory struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Group     string    `json:"group"`
	Available float64   `json:"available"`
	Usual     float64   `json:"usual"`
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
