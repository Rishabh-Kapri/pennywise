package service

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils/narration"
)

// accountNumberSuffix is the last four digits of a printed (often masked)
// account number — the same thing accounts.suffix stores.
func accountNumberSuffix(number string) string {
	var digits []rune
	for _, r := range number {
		if unicode.IsDigit(r) {
			digits = append(digits, r)
		}
	}
	if len(digits) < 4 {
		return ""
	}
	return string(digits[len(digits)-4:])
}

// cleanStatementSections validates every row, drops sections left empty with
// no balances, repairs debit/credit calls the running balance contradicts, and
// assigns stable row IDs. It returns how many rows were dropped.
func cleanStatementSections(sections []model.StatementSection) ([]model.StatementSection, int) {
	dropped := 0
	out := make([]model.StatementSection, 0, len(sections))
	for _, s := range sections {
		s.PeriodStart = validDatePtr(s.PeriodStart)
		s.PeriodEnd = validDatePtr(s.PeriodEnd)

		rows := make([]model.StatementRow, 0, len(s.Rows))
		for _, r := range s.Rows {
			if _, err := time.Parse("2006-01-02", r.Date); err != nil {
				dropped++
				continue
			}
			// "HH:MM" or nothing: a reader's stray text isn't a time.
			r.Time = model.ParseStatementTime(r.Time)
			r.Amount = roundCents(r.Amount)
			if r.Amount <= 0 || !r.Direction.Valid() {
				dropped++
				continue
			}
			if r.Description == "" {
				r.Description = r.Payee
			}
			if r.Description == "" {
				dropped++
				continue
			}
			readNarration(&r, s.Kind == model.StatementKindCard)
			classifyStatementRow(&r, s.Kind == model.StatementKindCard)
			stripEMIOffer(&r)
			rows = append(rows, r)
		}
		s.Rows = rows
		if len(s.Rows) == 0 && s.OpeningBalance == nil && s.ClosingBalance == nil {
			continue
		}
		repairDirectionsFromBalance(s.Rows)
		out = append(out, s)
	}
	for i := range out {
		for j := range out[i].Rows {
			out[i].Rows[j].ID = fmt.Sprintf("%d-%d", i, j)
		}
	}
	return out, dropped
}

// readNarration cleans a row's narration and keeps what it states: channel,
// merchant, UPI address, reference and value date. Running it twice is
// harmless: the second pass finds nothing more to trim.
func readNarration(r *model.StatementRow, card bool) {
	line := narration.ParseStatementRow(r.Description, narration.Hint{CardAccount: card})
	if line.Clean != r.Description {
		if r.RawDescription == "" {
			r.RawDescription = r.Description
		}
		r.Description = line.Clean
	}
	r.Channel, r.Merchant, r.VPA = line.Channel, line.Merchant, line.VPA
	if r.Reference == "" {
		r.Reference = line.Ref
	}
	if line.ValueDate != "" {
		r.ValueDate = line.ValueDate
		if d := absDayDiff(r.Date, line.ValueDate); d > statementValueDateSlackDays {
			r.ValueDateMismatch = true
		}
	}
	if r.Payee == "" && line.Channel != "" && line.Merchant != "" {
		r.Payee = titleCase(line.Merchant)
	}
}

// titleCase turns a key-form merchant ("BLUE TOKAI COFFEE") into a payee
// name ("Blue Tokai Coffee").
func titleCase(s string) string {
	words := strings.Fields(strings.ToLower(s))
	for i, w := range words {
		first, size := utf8.DecodeRuneInString(w)
		words[i] = string(unicode.ToTitle(first)) + w[size:]
	}
	return strings.Join(words, " ")
}

func validDatePtr(d *string) *string {
	if d == nil {
		return nil
	}
	if _, err := time.Parse("2006-01-02", *d); err != nil {
		return nil
	}
	return d
}

// repairDirectionsFromBalance uses the printed running balance to check the
// model's debit/credit calls. Between two rows that both show a balance, the
// change equals the newer row's amount with one sign or the other. Which sign
// means "credit" depends on the statement — a bank balance rises with credits,
// a card's outstanding balance falls — so the convention is taken from the
// majority of rows, and only the minority that contradicts it is flipped.
// With fewer than three checkable rows nothing is changed.
func repairDirectionsFromBalance(rows []model.StatementRow) {
	// Keep the printed order for row IDs. An unclear order within a day
	// also makes that day's first and last balances unsafe to use.
	order := 0
	ambiguous := make(map[string]bool)
	for i := 1; i < len(rows); i++ {
		a, b := rows[i-1], rows[i]
		step := strings.Compare(b.Date, a.Date)
		if step == 0 {
			if a.Time == "" || b.Time == "" || a.Time == b.Time {
				ambiguous[a.Date] = true
				continue
			}
			step = strings.Compare(b.Time, a.Time)
		}
		if order != 0 && order != step {
			return // mixed ordering
		}
		order = step
	}
	if order == 0 {
		return
	}

	type check struct {
		index int
		sign  int // +1: delta == signed amount, -1: delta == -signed amount
	}
	var checks []check
	agree, disagree := 0, 0
	for i := 1; i < len(rows); i++ {
		older, newer := i-1, i
		if order < 0 {
			older, newer = newer, older
		}
		prev, cur := rows[older].Balance, rows[newer].Balance
		if prev == nil || cur == nil || ambiguous[rows[older].Date] || ambiguous[rows[newer].Date] {
			continue
		}
		delta := roundCents(*cur - *prev)
		signed := rows[newer].SignedAmount()
		switch {
		case math.Abs(delta-signed) < amountEpsilon*2:
			checks = append(checks, check{newer, 1})
			agree++
		case math.Abs(delta+signed) < amountEpsilon*2:
			checks = append(checks, check{newer, -1})
			disagree++
		}
	}
	if len(checks) < 3 || agree == disagree {
		return
	}
	convention := 1
	if disagree > agree {
		convention = -1
	}
	for _, c := range checks {
		if c.sign == convention {
			continue
		}
		r := &rows[c.index]
		if r.Direction == model.StatementCredit {
			r.Direction = model.StatementDebit
		} else {
			r.Direction = model.StatementCredit
		}
		r.DirectionCorrected = true
	}
}
