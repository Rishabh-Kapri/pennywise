package model

import "github.com/google/uuid"

// Scenario is a possible decision, kept apart from the live budget.
type Scenario struct {
	ID    uuid.UUID      `json:"id"`
	Name  string         `json:"name"`
	Items []ScenarioItem `json:"items"`
}

// ScenarioItem is one assumption: money that would come or go.
type ScenarioItem struct {
	Name string `json:"name"`
	// Amount is negative for a cost.
	Amount float64 `json:"amount"`
	Date   string  `json:"date"`
	// Monthly repeats it from Date until Until, or for good.
	Monthly   bool       `json:"monthly,omitempty"`
	Until     string     `json:"until,omitempty"`
	AccountID *uuid.UUID `json:"accountId,omitempty"`
}

// Comparison sets the live plan next to a scenario over the next year.
type Comparison struct {
	From string       `json:"from"`
	Live ScenarioSide `json:"live"`
	With ScenarioSide `json:"with"`
}

type ScenarioSide struct {
	// Balances are all checking and savings together at the end of each day.
	Balances []float64       `json:"balances"`
	Lowest   float64         `json:"lowest"`
	LowestOn string          `json:"lowestOn"`
	Short    []ScenarioShort `json:"short"`
	// MonthlyLeft is what expected income leaves after needs and goals.
	MonthlyLeft float64 `json:"monthlyLeft"`
	// Covered is the emergency fund's months, when there's such a goal.
	Covered *float64       `json:"covered,omitempty"`
	Goals   []ScenarioGoal `json:"goals"`
}

type ScenarioShort struct {
	Account string  `json:"account"`
	Date    string  `json:"date"`
	Amount  float64 `json:"amount"`
}

type ScenarioGoal struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Projected string    `json:"projected,omitempty"`
	OnTrack   bool      `json:"onTrack"`
}
