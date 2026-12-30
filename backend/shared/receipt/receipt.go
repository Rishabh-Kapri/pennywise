// Package receipt turns what a model read off a receipt into a split of the
// payment it belongs to. The model only copies what is printed; everything
// that has to add up is worked out here, and nothing is suggested when it
// doesn't.
package receipt

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

// MaxPages and MaxBytes bound one receipt, including all its attached files.
const (
	MaxPages = 8
	MaxBytes = 40 << 20
)

// rounding is how far, in paise, a bill's lines may be from its total, and the
// total from what was paid: shops round to the rupee and don't always print it.
const rounding = 100

// CurrencyProblem stops a receipt that names another currency. Many Indian
// receipts print none, and older readings didn't capture it, so blank is fine.
func CurrencyProblem(currency string) string {
	switch strings.ToUpper(strings.TrimSpace(currency)) {
	// Models don't always turn a printed "Rs" into the code they are asked for.
	case "", model.BudgetCurrency, "RS", "RS.", "₹":
		return ""
	}
	return "The receipt's currency couldn't be confirmed as INR. Check the payment and enter its amount in rupees."
}

func paise(v float64) int64 { return int64(math.Round(v * 100)) }

// Suggest divides paid, the payment's amount without its sign, over the
// categories of the receipt's items. Delivery, tax and discounts are shared by
// price, except discounts already in the prices (Included).
func Suggest(r model.Receipt, paid float64) model.ReceiptSuggestion {
	return suggest(r, paid, Included(r, paid))
}

// SuggestUnpaid is Suggest for a bill without a payment. Nothing confirms its
// total, so every charge and discount has to fit.
func SuggestUnpaid(r model.Receipt) model.ReceiptSuggestion {
	return suggest(r, r.Total, nil)
}

// Included returns which extras are discounts the item prices already have.
// Shops print what was saved again under the items, and models copy it. That
// is only believed when the payment confirms the total and the items come to
// it without them; otherwise a misread total could pass.
func Included(r model.Receipt, paid float64) []int {
	total := paise(r.Total)
	if off := total - paise(paid); total <= 0 || max(off, -off) > rounding {
		return nil
	}
	fits := func(out []int) bool {
		items, extras := tidy(without(r, out))
		return len(items) > 0 && settle(cost(items), extras, total) == 0
	}
	var discounts []int
	for i, e := range r.Extras {
		if paise(e.Amount) < 0 {
			discounts = append(discounts, i)
		}
	}
	if len(discounts) == 0 || fits(nil) {
		return nil
	}
	for _, i := range discounts {
		if one := []int{i}; fits(one) {
			return one
		}
	}
	if fits(discounts) {
		return discounts
	}
	return nil
}

// without is r with the extras at those places left out.
func without(r model.Receipt, out []int) model.Receipt {
	var kept []model.ReceiptExtra
	for i, e := range r.Extras {
		if !slices.Contains(out, i) {
			kept = append(kept, e)
		}
	}
	r.Extras = kept
	return r
}

func cost(items []model.ReceiptItem) (sum int64) {
	for _, it := range items {
		sum += paise(it.Amount)
	}
	return sum
}

func suggest(r model.Receipt, paid float64, included []int) model.ReceiptSuggestion {
	s := model.ReceiptSuggestion{Shop: r.Shop, Date: r.Date, Parts: []model.ReceiptPart{}}
	if problem := CurrencyProblem(r.Currency); problem != "" {
		s.Problem = problem
		return s
	}
	items, extras := tidy(without(r, included))
	stop := func(format string, args ...any) model.ReceiptSuggestion {
		s.Problem, s.Items = fmt.Sprintf(format, args...), items
		return s
	}
	if len(items) == 0 {
		return stop("No items were found. Check that the photo shows the whole receipt.")
	}
	total := paise(r.Total)
	if total <= 0 {
		return stop("The receipt's total couldn't be read.")
	}
	bought := cost(items)
	if off := settle(bought, extras, total); off != 0 {
		return stop("The items read come to %s %s than the receipt's total of %s, so one may be wrong or missing.",
			rupees(max(off, -off)), map[bool]string{true: "more", false: "less"}[off > 0], rupees(total))
	}
	if off := total - paise(paid); max(off, -off) > rounding {
		return stop("The receipt comes to %s, but this payment is %s.", rupees(total), rupees(paise(paid)))
	}

	total = paise(paid)
	s.Shared = float64(total-bought) / 100
	at := map[uuid.UUID]int{}
	var seen, given int64
	for _, it := range items {
		// Rounding the running total, not each share, keeps the sum exact.
		seen += paise(it.Amount)
		upTo := int64(math.Round(float64(total) * float64(seen) / float64(bought)))
		share := upTo - given
		given = upTo

		key := uuid.Nil
		if it.CategoryID != nil {
			key = *it.CategoryID
		}
		i, ok := at[key]
		if !ok {
			i = len(s.Parts)
			at[key] = i
			s.Parts = append(s.Parts, model.ReceiptPart{CategoryID: it.CategoryID})
		}
		p := &s.Parts[i]
		p.Amount = float64(paise(p.Amount)+share) / 100
		p.Items = append(p.Items, it)
	}
	return s
}

// tidy drops lines that cost nothing. An item with a negative amount is a
// discount printed among the items.
func tidy(r model.Receipt) (items []model.ReceiptItem, extras []int64) {
	for _, it := range r.Items {
		switch amount := paise(it.Amount); {
		case amount > 0:
			items = append(items, it)
		case amount < 0:
			extras = append(extras, amount)
		}
	}
	for _, e := range r.Extras {
		if amount := paise(e.Amount); amount != 0 {
			extras = append(extras, amount)
		}
	}
	return items, extras
}

// settle includes every charge and discount it is given. The reader excludes taxes
// already in the prices. If that is unclear, a person must check the total.
func settle(bought int64, extras []int64, total int64) int64 {
	off := bought - total
	for _, e := range extras {
		off += e
	}
	if off >= -rounding && off <= rounding {
		return 0
	}
	return off
}

// rupees prints paise the way the apps do: ₹1,23,456 or ₹99.50.
func rupees(p int64) string {
	whole := strconv.FormatInt(p/100, 10)
	if len(whole) > 3 {
		head, tail := whole[:len(whole)-3], whole[len(whole)-3:]
		var groups []string
		for len(head) > 2 {
			groups = append([]string{head[len(head)-2:]}, groups...)
			head = head[:len(head)-2]
		}
		whole = strings.Join(append(append([]string{head}, groups...), tail), ",")
	}
	if p%100 != 0 {
		return fmt.Sprintf("₹%s.%02d", whole, p%100)
	}
	return "₹" + whole
}
