package billread

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/datetext"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

const money = `(?:(?:₹|rs\.?|inr)\s*([\d,]+(?:\.\d{1,2})?)|([\d,]+\.\d{2}))(?:[^\d,.]|[.,]?\s|[.,]?$)`

var (
	amountDueRe = regexp.MustCompile(`(?i)\b(?:(?:total\s+)?amount\s+(?:due|payable|to\s+be\s+paid)|(?:net|total)\s+(?:amount\s+)?(?:payable|due)|payable\s+amount|bill\s+amount)\b([^\d₹]{0,30}?)` + money)
	dueDateRe   = regexp.MustCompile(`(?i)\b(?:due\s+date|(?:pay|payable|due)\s+(?:by|on)|last\s+date)\b[^\d\n]{0,25}\n?[^\d\n]{0,10}((?:\d|[a-z]{3,9}\s\d).{4,24})`)
	customerRe  = regexp.MustCompile(`(?i)\b(?:consumer|connection|customer|account|policy|broadband|loan|subscriber|relationship)\s*(?:no|number|id)\b[\s.:#-]*([a-z0-9][a-z0-9/-]{5,24})`)
)

// FromText reads a bill's text by fixed rules, for when no model may see it.
// It only answers when the text leaves no doubt: a value that is given twice in
// different ways is left blank. It never says who the bill is from.
func FromText(text string) model.BillNotice {
	var n model.BillNotice
	var amounts, dates, customers []string
	for _, m := range amountDueRe.FindAllStringSubmatch(text, -1) {
		if strings.Contains(strings.ToLower(m[1]), "after") { // the higher amount for paying late
			continue
		}
		amounts = append(amounts, strings.ReplaceAll(m[2]+m[3], ",", ""))
	}
	for _, m := range dueDateRe.FindAllStringSubmatch(text, -1) {
		if found := datetext.Find(m[1]); len(found) > 0 && found[0].Year > 0 {
			d := found[0]
			dates = append(dates, time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC).Format(time.DateOnly))
		}
	}
	for _, m := range customerRe.FindAllStringSubmatch(text, -1) {
		if c := Connection(m[1]); c != "" {
			customers = append(customers, c)
		}
	}
	if len(amounts) > 0 {
		first, _ := strconv.ParseFloat(amounts[0], 64)
		n.Amount = first
		for _, a := range amounts {
			if other, _ := strconv.ParseFloat(a, 64); other != first {
				n.Amount = 0
			}
		}
	}
	n.DueDate, n.Connection = agreed(dates), agreed(customers)
	return n
}

// agreed is the one value all of values have, or "".
func agreed(values []string) string {
	for _, v := range values {
		if v != values[0] {
			return ""
		}
	}
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
