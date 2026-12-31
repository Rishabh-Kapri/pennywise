// Package bankexport reads a statement file exported from the bank, not a
// PDF: CSV, or HDFC's "~|~"-separated card export. Nothing is guessed:
// columns are found by their header names, and the direction comes from
// which column an amount is in, its sign, or a Dr/Cr column. A direction that
// can't be read fails the import: the balance check can't catch a wrong one,
// since a bank's opening balance is worked out from the first row.
package bankexport

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type adapter struct{}

func New() ports.StatementImport { return adapter{} }

// ExtractStatement implements [ports.StatementImport]. passwords are for
// PDFs; an export has none.
func (adapter) ExtractStatement(
	_ context.Context,
	data []byte,
	_ []string,
) (sharedModel.StatementExtractResponse, error) {
	res := sharedModel.StatementExtractResponse{Sections: []sharedModel.StatementSection{}, PasswordIndex: -1}
	if bytes.HasPrefix(bytes.TrimLeft(data, "\x00\t\r\n "), []byte("%PDF-")) {
		return res, errs.New(errs.CodeStatementExtractFailed,
			"Bank export reads CSV files, and this is a PDF. Pick a PDF reader for Read statement, or turn off From email if you only upload CSVs")
	}
	recs, err := records(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if err != nil {
		return res, errs.Wrap(errs.CodeStatementExtractFailed, "the file isn't a readable CSV", err)
	}

	p := parser{cardExport: bytes.Contains(data, []byte(cardSeparator))}
	for i, rec := range recs {
		if err := p.add(i+1, rec); err != nil {
			return res, err
		}
	}
	if p.cols == nil {
		return res, errs.New(errs.CodeStatementExtractFailed,
			"no header row with date, narration and amount columns found in the CSV")
	}
	if len(p.s.Rows) > 0 {
		if p.cols.amount >= 0 && p.cols.drcr < 0 && !p.signed && !p.typed {
			return res, errs.New(errs.CodeStatementExtractFailed, "missing payment direction in CSV: use signed amounts or debit/credit columns")
		}
		res.Sections = append(res.Sections, p.section())
	}
	return res, nil
}

// Match the header, since preambles and quoted amounts can contain commas.
// Keep this in sync with parseExport.ts.
var dateHeader = regexp.MustCompile(`(?i)date|\bdt\b|_dt\b`)
var moneyHeader = regexp.MustCompile(`(?i)amount|amt|debit|credit|withdraw|deposit|balance|money in|\bdr\b`)

func delimiter(data []byte) rune {
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		if !dateHeader.Match(line) || !moneyHeader.Match(line) {
			continue
		}
		best, count := ',', 1
		for _, sep := range []rune{',', ';', '\t', '|'} {
			if n := bytes.Count(line, []byte{byte(sep)}); n > count {
				best, count = sep, n
			}
		}
		if count > 1 {
			return best
		}
	}
	return ','
}

// cardSeparator splits the fields of HDFC's card export.
const cardSeparator = "~|~"

// records splits the file into trimmed fields: on "~|~" for HDFC's card
// export, else as CSV.
func records(data []byte) ([][]string, error) {
	var recs [][]string
	if bytes.Contains(data, []byte(cardSeparator)) {
		for line := range strings.SplitSeq(string(data), "\n") {
			recs = append(recs, strings.Split(line, cardSeparator))
		}
	} else {
		r := csv.NewReader(bytes.NewReader(data))
		r.Comma = delimiter(data)
		r.FieldsPerRecord = -1
		r.LazyQuotes = true
		for {
			rec, err := r.Read()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return nil, err
			}
			recs = append(recs, rec)
		}
	}
	for _, rec := range recs {
		for i := range rec {
			rec[i] = strings.TrimSpace(rec[i])
		}
	}
	return recs, nil
}

// parser reads the file top to bottom. Lines before the transactions' header
// row and after its last row are the bank's summary (card.go).
type parser struct {
	signed bool // at least one nonzero amount carries a sign
	typed  bool // Type supplies the direction for every payment

	s     sharedModel.StatementSection
	cols  *columns
	ended bool   // the transactions table is over
	next  string // the card summary table whose values come next: account, points or loans
	// cardExport is HDFC's card export, which marks credits "Cr" and leaves
	// the direction of a debit empty.
	cardExport bool
}

func (p *parser) add(line int, rec []string) error {
	// Skipping a payment would leave a statement that still checks out. The
	// card's loan table has dates and amounts of its own.
	if p.cols != nil && p.next != "loans" && p.brokenDate(rec) {
		return errs.New(errs.CodeStatementExtractFailed, "unreadable date at CSV record %d", line)
	}
	switch {
	case p.cols == nil:
		if p.cols = header(rec); p.cols == nil {
			p.summary(rec)
		} else {
			p.cols.blankDebit = p.cardExport
		}
	case !p.ended:
		row, err := p.cols.row(line, rec)
		if err != nil {
			return err
		}
		if row.Date != "" {
			if row.Amount == 0 {
				return nil // a dated mandate check is still inside the table
			}
			if p.cols.amount >= 0 {
				if err := p.paymentDirection(&row, rec, line); err != nil {
					return err
				}
			}
			row.Line = line
			p.s.Rows = append(p.s.Rows, row)
		} else if len(p.s.Rows) > 0 && !blank(rec) {
			// The first line that isn't a transaction ends the table: an EMI
			// table after it has dates and amounts too.
			p.ended = true
			p.summary(rec)
		}
	default:
		// A broken line in the middle of the table must not turn a partial
		// import into a verified statement. The card's loan table is separate.
		if p.next != "loans" {
			// row still has the amount when only the direction is unreadable.
			if row, _ := p.cols.row(line, rec); row.Amount != 0 {
				return errs.New(errs.CodeStatementExtractFailed, "another payment appears after the end of the CSV table at record %d", line)
			}
		}
		p.summary(rec)
	}
	return nil
}

// dateShaped finds a cell that starts like a date, real or not: "31/11/26",
// "2026-13-01", "9.11.2026", "9 Nov". Totals ("10,000.00", "Total") don't.
var dateShaped = regexp.MustCompile(`(?i)^(?:` +
	`\d{1,2} ?[-/.] ?\d{1,2} ?[-/.] ?(?:\d{4}|\d{2})|` +
	`\d{1,2},\d{1,2},\d{4}|` +
	`\d{4} ?[-/.] ?\d{1,2} ?[-/.] ?\d{1,2}|` +
	`(?:19|20)\d{6}|` +
	`\d{1,2}[-/., ]*` + monthName + `|` +
	monthName + `[-/., ]*\d{1,2}[-/., ]+\d{2,4}` +
	`)(?:\D|$)`)

const monthName = `(?:jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*`

// brokenDate tells a payment whose date can't be read from the bank's footer,
// which can carry amounts too ("Total,,10"). A payment has something shaped
// like a date, a narration and money, or its amount is exactly what takes the
// row before it to its balance.
func (p *parser) brokenDate(rec []string) bool {
	c, when := p.cols, p.cols.when(rec)
	if _, ok := parseDate(when); ok {
		return false
	}
	var money []string // the filled debit, credit or amount cells
	for _, i := range []int{c.debit, c.credit, c.amount} {
		s := field(rec, i)
		if v, ok := amount(s); (ok && v != 0) || (!ok && s != "" && s != "-") {
			money = append(money, s)
		}
	}
	if len(money) > 0 && field(rec, c.narration) != "" && dateShaped.MatchString(when) {
		return true
	}
	if p.ended || len(p.s.Rows) == 0 || len(money) != 1 {
		return false
	}
	prev := p.s.Rows[len(p.s.Rows)-1]
	moved, ok := amount(money[0])
	balance, hasBalance := amount(field(rec, c.balance))
	if !ok || !hasBalance || prev.Balance == nil {
		return false
	}
	return round(math.Abs(balance-*prev.Balance)) == math.Abs(moved) || // oldest first
		balance == round(*prev.Balance-prev.SignedAmount()) // newest first
}

func (p *parser) section() sharedModel.StatementSection {
	s := p.s
	if newestFirst(s.Rows) {
		slices.Reverse(s.Rows)
	}
	first, last := s.Rows[0], s.Rows[len(s.Rows)-1]
	s.PeriodStart, s.PeriodEnd = &first.Date, &last.Date
	if s.TotalDue != nil || s.AccountNumber != "" {
		s.Kind = sharedModel.StatementKindCard
		return s
	}
	s.Kind = sharedModel.StatementKindBank
	if first.Balance != nil && last.Balance != nil {
		opening := round(*first.Balance - first.SignedAmount())
		s.OpeningBalance, s.ClosingBalance = &opening, last.Balance
	}
	return s
}

// columns are a header row's column indexes; -1 when it has none.
type columns struct {
	typeCol int // may contain payment methods instead of directions

	date, narration, ref, debit, credit, amount, drcr, balance, rewards int

	blankDebit bool // an empty direction means debit
}

// header finds the columns in rec, or nil when it isn't the header row: that
// needs a date, a narration, and either debit and credit or an amount.
func header(rec []string) *columns {
	c := columns{date: -1, narration: -1, ref: -1, debit: -1, credit: -1, amount: -1, drcr: -1, balance: -1, rewards: -1}
	valueDate := -1
	c.typeCol = -1
	for i, h := range rec {
		h = strings.Join(strings.FieldsFunc(strings.ToLower(h), func(r rune) bool {
			return r < 'a' || r > 'z'
		}), " ")
		word := strings.SplitN(h, " ", 2)[0]
		set := func(col *int) {
			if *col < 0 {
				*col = i
			}
		}
		switch {
		case h == "value date" || h == "value dt" || h == "value dat":
			set(&valueDate)
		case strings.Contains(h, "date") || h == "dt" || strings.HasSuffix(h, " dt"):
			set(&c.date)
		case containsAny(h, "narration", "description", "particulars", "details", "remark", "memo", "payee", "narrative", "transaction text"):
			set(&c.narration)
		case containsAny(h, "debit credit", "credit debit", "dr cr", "cr dr") || h == "direction" || h == "d c":
			set(&c.drcr)
		case h == "type" || h == "transaction type":
			set(&c.typeCol)
		case strings.Contains(h, "balance") || h == "bal" || h == "closing bal":
			set(&c.balance)
		case word == "dr" || strings.HasSuffix(h, " dr") || containsAny(h, "debit", "withdraw", "money out", "paid out", "outflow"):
			set(&c.debit)
		case word == "cr" || strings.HasSuffix(h, " cr") || containsAny(h, "credit", "deposit", "money in", "paid in", "inflow"):
			set(&c.credit)
		case containsAny(h, "reward", "points"):
			set(&c.rewards)
		case containsAny(h, "ref", "chq", "cheque"):
			set(&c.ref)
		case word == "amt" || strings.Contains(h, "amount"):
			set(&c.amount)
		}
	}
	if c.date < 0 {
		c.date = valueDate
	}
	split := c.debit >= 0 && c.credit >= 0
	if c.date < 0 || c.narration < 0 || (!split && c.amount < 0) {
		return nil
	}
	if split {
		c.amount = -1
	}
	return &c
}

// isoTime is the "T" between a date and its time: "2026-11-09T13:45:12".
var isoTime = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})T(\d)`)

// when is the date cell, with a space between the date and any time.
func (c columns) when(rec []string) string {
	return isoTime.ReplaceAllString(field(rec, c.date), "$1 $2")
}

// row leaves Date empty for non-transaction lines. A dated zero is valid,
// but an unreadable amount must never be interpreted as zero.
func (c columns) row(line int, rec []string) (sharedModel.StatementRow, error) {
	when := c.when(rec)
	date, ok := parseDate(when)
	if !ok {
		return sharedModel.StatementRow{}, nil
	}
	row := sharedModel.StatementRow{
		Date:        date,
		Time:        exportTime(when),
		Description: strings.Join(strings.Fields(field(rec, c.narration)), " "),
		Reference:   field(rec, c.ref),
		Direction:   sharedModel.StatementDebit,
	}
	if c.amount < 0 { // debit and credit columns; the unused one is empty or 0.00
		dr, cr := field(rec, c.debit), field(rec, c.credit)
		debit, hasDebit := amount(dr)
		credit, hasCredit := amount(cr)
		if (!hasDebit && !hasCredit) || (!hasDebit && dr != "" && dr != "-") || (!hasCredit && cr != "" && cr != "-") {
			return row, errs.New(errs.CodeStatementExtractFailed, "unreadable debit or credit at CSV record %d", line)
		}
		if debit != 0 && credit != 0 {
			return row, errs.New(errs.CodeStatementExtractFailed, "both debit and credit are nonzero at CSV record %d", line)
		}
		row.Amount = math.Abs(debit)
		if credit != 0 {
			row.Amount, row.Direction = math.Abs(credit), sharedModel.StatementCredit
		}
	} else {
		v, ok := amount(field(rec, c.amount))
		if !ok {
			return row, errs.New(errs.CodeStatementExtractFailed, "unreadable amount at CSV record %d", line)
		}
		row.Amount = math.Abs(v)
		if c.drcr >= 0 {
			// a zero amount has no direction to get wrong, and add drops it
			if row.Direction, ok = c.direction(rec, v); !ok && v != 0 {
				return row, errs.New(errs.CodeStatementExtractFailed, "missing or unreadable direction at CSV record %d", line)
			}
		} else if v > 0 { // a signed amount
			row.Direction = sharedModel.StatementCredit
		}
	}
	if b, ok := amount(field(rec, c.balance)); ok {
		row.Balance = &b
	}
	if n, ok := points(field(rec, c.rewards)); ok && n != 0 {
		row.RewardPoints = &n
	}
	return row, nil
}

// direction reads the Dr/Cr column. An empty one is a debit only when the
// amount is negative or the export leaves debits empty.
func (c columns) direction(rec []string, amount float64) (sharedModel.StatementDirection, bool) {
	s := field(rec, c.drcr)
	if s == "" {
		return sharedModel.StatementDebit, amount < 0 || (c.blankDebit && c.drcr < len(rec))
	}
	switch s {
	case "+":
		return sharedModel.StatementCredit, true
	case "-":
		return sharedModel.StatementDebit, true
	}
	// "Money In", "MONEY_IN" and "money-in" are one label, "Cr." and "(CR)" another.
	label := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
	switch label {
	case "c", "cr", "credit", "credited", "deposit", "deposited", "in", "inflow", "incoming", "moneyin", "paidin", "received":
		return sharedModel.StatementCredit, true
	case "d", "dr", "debit", "debited", "withdrawal", "withdrawn", "withdraw", "out", "outflow", "outgoing", "moneyout", "paidout", "sent":
		return sharedModel.StatementDebit, true
	}
	return "", false
}

func field(rec []string, i int) string {
	if i < 0 || i >= len(rec) {
		return ""
	}
	return rec[i]
}

// An unsigned magnitude can take either direction. An explicit sign or
// suffix must agree with the direction supplied by the bank.
func (p *parser) paymentDirection(row *sharedModel.StatementRow, rec []string, line int) error {
	if p.cols.drcr < 0 {
		if err := p.applyType(row, rec, line); err != nil {
			return err
		}
	}
	raw := cleanAmount(field(rec, p.cols.amount))
	number := strings.TrimPrefix(raw, "INR")
	debit := strings.HasPrefix(number, "-") || strings.HasSuffix(raw, "DR") ||
		(strings.HasPrefix(raw, "(") && strings.HasSuffix(raw, ")"))
	credit := strings.HasPrefix(number, "+") || strings.HasSuffix(raw, "CR")
	if (debit && row.Direction == sharedModel.StatementCredit) || (credit && row.Direction == sharedModel.StatementDebit) {
		return errs.New(errs.CodeStatementExtractFailed, "conflicting payment direction at CSV record %d", line)
	}
	p.signed = p.signed || debit || credit
	return nil
}

// Type can describe the payment method instead. Only use it as a direction
// when every payment has a direction label. Never mix the two conventions.
func (p *parser) applyType(row *sharedModel.StatementRow, rec []string, line int) error {
	var direction sharedModel.StatementDirection
	switch strings.ToLower(field(rec, p.cols.typeCol)) {
	case "d", "dr", "dr.", "debit", "withdrawal", "out", "outflow", "-":
		direction = sharedModel.StatementDebit
	case "c", "cr", "cr.", "credit", "deposit", "in", "inflow", "+":
		direction = sharedModel.StatementCredit
	}
	typed := direction != ""
	if len(p.s.Rows) > 0 && p.typed != typed {
		return errs.New(errs.CodeStatementExtractFailed, "inconsistent direction in CSV Type column at record %d", line)
	}
	p.typed = typed
	if typed {
		row.Direction = direction
	}
	return nil
}

func blank(rec []string) bool { return strings.Join(rec, "") == "" }

var amountFormatting = strings.NewReplacer(",", "", "₹", "", " ", "")

func cleanAmount(s string) string {
	return amountFormatting.Replace(strings.ToUpper(s))
}

// amount reads "78,000.00", "-727.00", "3,54,143.00", "407047.77 Cr".
func amount(s string) (float64, bool) {
	s = cleanAmount(s)
	negative := strings.HasSuffix(s, "DR") || (strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")"))
	s = strings.TrimSuffix(strings.TrimSuffix(s, "CR"), "DR")
	s = strings.TrimPrefix(strings.TrimSuffix(strings.TrimPrefix(s, "("), ")"), "INR")
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	if negative {
		v = -math.Abs(v)
	}
	return round(v), true
}

// points reads "+ 25", "- 10", "11,122".
func points(s string) (int, bool) {
	n, err := strconv.Atoi(strings.NewReplacer(" ", "", ",", "", "+", "").Replace(s))
	return n, err == nil
}

// dateLayouts are day-first, as Indian banks print them.
var dateLayouts = []string{
	"2,1,2006", // ICICI quotes comma-separated dates in CSV.
	"02/01/06", "02/01/2006", "2/1/06", "2/1/2006",
	"2-1-06", "2-1-2006", "2-Jan-06", "2-Jan-2006", "2/Jan/2006",
	"2 Jan 06", "2 Jan 2006", "2 Jan, 2006", "2 January 2006", "2006-01-02", "2006/01/02", "20060102",
}

// parseDate reads a date, ignoring a time after it ("03/09/2026 16:45:49"),
// which the row reads on its own (ParseStatementTime).
func parseDate(s string) (string, bool) {
	for _, v := range []string{s, strings.SplitN(s, " ", 2)[0]} {
		for _, layout := range dateLayouts {
			if t, err := time.Parse(layout, v); err == nil {
				return t.Format("2006-01-02"), true
			}
		}
	}
	return "", false
}

// exportTime is the row's time. HDFC's export stamps lines without one (fees,
// GST, payments) "00:00:00", so a midnight to the second counts as none.
func exportTime(s string) string {
	if strings.Contains(s, "00:00:00") {
		return ""
	}
	return sharedModel.ParseStatementTime(s)
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func round(v float64) float64 { return math.Round(v*100) / 100 }
