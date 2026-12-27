package service

import (
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/receipt"
)

// receiptMaxAge is how old a bill may be before its date is checked by a
// person: a misread year is likelier.
const receiptMaxAge = 365 * 24 * time.Hour

// receiptDraft is the transaction a bill asks for, and what a person has to
// fill in first ("" when nothing). It never guesses: a date that can't be right
// is left out.
func receiptDraft(u model.ReceiptUpload) (d model.ReceiptDraft, missing string) {
	if u.Receipt == nil {
		return d, "This bill couldn't be read."
	}
	r := *u.Receipt
	d.Shop, d.Amount = strings.TrimSpace(r.Shop), math.Round(r.Total*100)/100
	if d.Amount <= 0 {
		d.Amount = 0
	}
	if day, err := time.Parse(time.DateOnly, r.Date); err == nil &&
		!day.After(u.CreatedAt.Add(24*time.Hour)) && u.CreatedAt.Sub(day) < receiptMaxAge {
		d.Date = r.Date
	}
	// The items' categories: all of them when they add up, else the one most
	// was spent on. The rest can still be split from the payment's receipt.
	spent, most := map[uuid.UUID]float64{}, 0.0
	for _, it := range r.Items {
		if it.CategoryID == nil {
			continue
		}
		spent[*it.CategoryID] += it.Amount
		if spent[*it.CategoryID] > most {
			most, d.CategoryID = spent[*it.CategoryID], it.CategoryID
		}
	}
	if d.Amount == 0 && len(r.Items) == 0 {
		return d, "This doesn't look like a bill."
	}
	if problem := receipt.CurrencyProblem(r.Currency); problem != "" {
		d.Amount = 0 // do not prefill an INR form or look up matches in another currency
		return d, problem
	}
	suggested := receipt.Suggest(r, d.Amount)
	if suggested.Problem == "" && len(suggested.Parts) > 1 {
		for _, p := range suggested.Parts {
			if p.CategoryID == nil || p.Amount <= 0 {
				d.Parts = nil
				break
			}
			d.Parts = append(d.Parts, model.CategoryPart{CategoryID: *p.CategoryID, Amount: p.Amount})
		}
	}

	var blank []string
	for _, field := range []struct {
		name string
		read bool
	}{{"shop", d.Shop != ""}, {"date", d.Date != ""}, {"total", d.Amount > 0}} {
		if !field.read {
			blank = append(blank, field.name)
		}
	}
	switch n := len(blank); {
	case n == 1:
		return d, "The " + blank[0] + " couldn't be read."
	case n > 1:
		return d, "The " + strings.Join(blank[:n-1], ", ") + " and " + blank[n-1] + " couldn't be read."
	case suggested.Problem != "":
		// Items that don't add up to it are the only sign that a total was misread.
		return d, suggested.Problem + " Check the amount before you add it."
	case d.CategoryID == nil:
		return d, "None of your categories fits what was bought."
	}
	return d, ""
}

func samePaise(a, b float64) bool { return math.Abs(a-b) < 0.005 }
