package ports

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// PastShown is what predict told the model about earlier payments, for the
// person who asked to look on.
type PastShown struct {
	// Choices are earlier payments to the same merchant.
	Choices []model.MemoryPast
	// People are where UPI payments to people went, of From to To rupees in the
	// last Months, the most common first.
	People   []PeopleShown
	From, To float64
	Months   int
}

// PeopleShown is one payee and category, and how many payments went there.
type PeopleShown struct {
	Payee    string `json:"payee"`
	Category string `json:"category"`
	Payments int    `json:"payments"`
	// SameTime of them were at about this time of day.
	SameTime int `json:"sameTime,omitempty"`
}

type pastShownKey struct{}

// WithPastShown hands see what each prediction made under ctx was shown.
func WithPastShown(ctx context.Context, see func(PastShown)) context.Context {
	return context.WithValue(ctx, pastShownKey{}, see)
}

// ShowPast tells whoever is looking on, if anyone.
func ShowPast(ctx context.Context, past PastShown) {
	if see, ok := ctx.Value(pastShownKey{}).(func(PastShown)); ok {
		see(past)
	}
}
