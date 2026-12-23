package model

import (
	"math"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"

	"github.com/google/uuid"
)

// CategoryPart is the share of a payment that belongs to one category, signed
// like the payment.
type CategoryPart struct {
	CategoryID uuid.UUID `json:"categoryId"`
	Amount     float64   `json:"amount"`
}

type CategoryParts []CategoryPart

func paise(amount float64) int64 { return int64(math.Round(amount * 100)) }

// Split checks that parts divide total exactly and returns them rounded to the
// paisa, with the category of the largest. The database holds the same rules
// (category_parts_match).
func (parts CategoryParts) Split(total float64) (CategoryParts, uuid.UUID, error) {
	if len(parts) < 2 {
		return nil, uuid.Nil, errs.New(errs.CodeInvalidArgument, "a split needs at least two categories")
	}
	rounded := make(CategoryParts, len(parts))
	seen := make(map[uuid.UUID]bool, len(parts))
	var sum, largest int64
	var main uuid.UUID
	for i, p := range parts {
		amount := paise(p.Amount)
		switch {
		case p.CategoryID == uuid.Nil:
			return nil, uuid.Nil, errs.New(errs.CodeInvalidArgument, "every part of a split needs a category")
		case seen[p.CategoryID]:
			return nil, uuid.Nil, errs.New(errs.CodeInvalidArgument, "a split can use each category only once")
		case amount == 0 || (amount < 0) != (total < 0):
			return nil, uuid.Nil, errs.New(errs.CodeInvalidArgument, "every part of a split needs an amount, all money out or all money in")
		}
		seen[p.CategoryID] = true
		sum += amount
		if size := max(amount, -amount); size > largest {
			largest, main = size, p.CategoryID
		}
		rounded[i] = CategoryPart{CategoryID: p.CategoryID, Amount: float64(amount) / 100}
	}
	if sum != paise(total) {
		return nil, uuid.Nil, errs.New(errs.CodeInvalidArgument, "the parts add up to %.2f, but the payment is %.2f",
			math.Abs(float64(sum)/100), math.Abs(total))
	}
	return rounded, main, nil
}
