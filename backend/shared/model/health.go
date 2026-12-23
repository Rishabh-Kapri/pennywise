package model

// Health holds the indicators side by side. There's deliberately no score.
type Health struct {
	Month      string            `json:"month"`
	Indicators []HealthIndicator `json:"indicators"`
}

type HealthIndicator struct {
	// Key is savings, emergency, debt, fixed, cash, networth or goals.
	Key string `json:"key"`
	// Unit is percent, months, money or goals.
	Unit string `json:"unit"`
	// Value is nil when there isn't enough to work it out; Note says why.
	Value *float64 `json:"value"`
	// Of is the total a goals count is out of.
	Of   float64 `json:"of,omitempty"`
	Note string  `json:"note,omitempty"`
	// Inputs are the amounts behind the value, in the order they're used.
	Inputs []HealthInput `json:"inputs"`
	Trend  []HealthPoint `json:"trend"`
}

type HealthInput struct {
	Label  string  `json:"label"`
	Amount float64 `json:"amount"`
	Unit   string  `json:"unit,omitempty"`
}

type HealthPoint struct {
	Month string   `json:"month"`
	Value *float64 `json:"value"`
}

// HealthMonth is what the reports don't already say about a month.
type HealthMonth struct {
	Month string `json:"month"`
	// Fixed is what tracked payees and card instalments took.
	Fixed float64 `json:"fixed"`
	// Cash and Cards are balances at the end of the month.
	Cash  float64 `json:"cash"`
	Cards float64 `json:"cards"`
	// Fund is what the emergency fund's categories held at the end of it.
	Fund float64 `json:"fund"`
}
