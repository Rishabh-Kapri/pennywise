package service

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils/narration"

	"github.com/google/uuid"
)

// Everything in this file is deterministic: the model only reads the PDF.
// Merging its per-chunk output, validating rows, and deciding what matches the
// ledger happen here, where they can be tested and do not drift between runs.

const (
	// statementMatchWindowDays: a card purchase posts days after it is made,
	// and the ledger usually holds the email's (purchase) date.
	statementMatchWindowDays = 5
	// Near matches (amount differs) need a tighter date and textual evidence:
	// an amount mismatch alone would pair unrelated rows.
	statementNearWindowDays    = 3
	statementNearAmountRatio   = 0.05
	statementNearMinSimilarity = 0.5
	amountEpsilon              = 0.005
	// statementValueDateSlackDays: a value date this far from the row's date
	// is normal (a cheque clearing, a weekend); further is flagged.
	statementValueDateSlackDays = 2
	// statementRefWindowDays: a reference both sides state is the same
	// payment, so the dates may be further apart than an amount-only match.
	statementRefWindowDays = 15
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

// statementBalanceCheck compares opening + rows with the reported closing
// balance under either sign convention (see repairDirectionsFromBalance).
func statementBalanceCheck(s model.StatementSection) *model.StatementBalanceCheck {
	if s.OpeningBalance == nil || s.ClosingBalance == nil {
		return nil
	}
	sum := 0.0
	for _, r := range s.Rows {
		sum += r.SignedAmount()
	}
	asBank := roundCents(*s.OpeningBalance + sum)
	asCard := roundCents(*s.OpeningBalance - sum)
	reported := roundCents(*s.ClosingBalance)
	computed := asBank
	if math.Abs(asCard-reported) < math.Abs(asBank-reported) {
		computed = asCard
	}
	diff := roundCents(reported - computed)
	return &model.StatementBalanceCheck{
		Computed:   computed,
		Reported:   reported,
		Difference: diff,
		OK:         math.Abs(diff) < amountEpsilon*2,
	}
}

// statementPeriod is the declared period widened to cover every row: a
// statement's first rows can predate its printed period (posting lag).
func statementPeriod(s model.StatementSection) (string, string) {
	start, end := "", ""
	if s.PeriodStart != nil {
		start = *s.PeriodStart
	}
	if s.PeriodEnd != nil {
		end = *s.PeriodEnd
	}
	for _, r := range s.Rows {
		if start == "" || r.Date < start {
			start = r.Date
		}
		if end == "" || r.Date > end {
			end = r.Date
		}
	}
	return start, end
}

// reconcileStatementRows pairs statement rows with ledger transactions. Rows
// the user linked by hand (LinkedTransactionIDs) take their transactions
// first, many to many (linkedMatches). Every other pairing is one to one. A row whose reference one of a transaction's messages also stated is
// paired with it first (exact when the amounts agree). Then exact pairs (same signed amount, dates within the window) are taken
// first, closest date and most similar text winning; then near pairs (amount
// within 5%, close date, similar text) among what is left. used carries ledger
// IDs already claimed by another section mapped to the same account.
//
// ledgerOnly lists unmatched ledger rows dated inside [periodStart, periodEnd];
// txns may extend past the period by the match window so a lagging posting can
// still pair, but those extra rows are not "missing from the statement".
func reconcileStatementRows(
	rows []model.StatementRow,
	txns []model.StatementLedgerTxn,
	periodStart, periodEnd string,
	used map[uuid.UUID]bool,
) (matched []model.StatementMatch, missing []model.StatementRow, ledgerOnly []model.StatementLedgerTxn) {
	type candidate struct {
		row, txn   int
		dateDiff   int
		similarity float64
	}

	rowTaken := make([]bool, len(rows))
	txnTaken := make([]bool, len(txns))
	for j, t := range txns {
		if used[t.ID] {
			txnTaken[j] = true
		}
	}

	assign := func(cands []candidate, kind model.StatementMatchKind) {
		for _, c := range cands {
			if rowTaken[c.row] || txnTaken[c.txn] {
				continue
			}
			rowTaken[c.row] = true
			txnTaken[c.txn] = true
			used[txns[c.txn].ID] = true
			matched = append(matched, model.StatementMatch{
				Row:          rows[c.row],
				Transaction:  txns[c.txn],
				Kind:         kind,
				DateDiffDays: c.dateDiff,
			})
		}
	}

	// Linked by hand: the user's word beats any guess. Rows that share a
	// linked transaction form one group (three EMI lines one payment paid),
	// matched as a whole. A linked transaction that's gone, outside the
	// window or claimed by another section is left out; a row with none left
	// is matched like any other.
	matched = append(matched, linkedMatches(rows, txns, rowTaken, txnTaken, used)...)

	// Same reference: the same payment, whatever the text says.
	var byRef, byRefDiffers []candidate
	for i, r := range rows {
		ref := strings.ToUpper(strings.TrimSpace(r.Reference))
		if ref == "" {
			continue
		}
		for j, t := range txns {
			if txnTaken[j] || !hasRef(t.Refs, ref) {
				continue
			}
			dd := absDayDiff(r.Date, t.Date)
			if dd < 0 || dd > statementRefWindowDays {
				continue
			}
			c := candidate{i, j, dd, 1}
			if math.Abs(r.SignedAmount()-t.Amount) < amountEpsilon {
				byRef = append(byRef, c)
			} else {
				byRefDiffers = append(byRefDiffers, c)
			}
		}
	}
	assign(byRef, model.StatementMatchExact)
	assign(byRefDiffers, model.StatementMatchAmountDiffers)

	var exact, near []candidate
	for i, r := range rows {
		if rowTaken[i] {
			continue
		}
		signed := r.SignedAmount()
		for j, t := range txns {
			if txnTaken[j] {
				continue
			}
			dd := absDayDiff(r.Date, t.Date)
			if dd < 0 {
				continue
			}
			if math.Abs(signed-t.Amount) < amountEpsilon && dd <= statementMatchWindowDays {
				exact = append(exact, candidate{i, j, dd, statementTextSimilarity(r, t)})
				continue
			}
			if dd > statementNearWindowDays || (signed < 0) != (t.Amount < 0) || t.Amount == 0 {
				continue
			}
			if math.Abs(signed-t.Amount)/math.Abs(signed) > statementNearAmountRatio {
				continue
			}
			if sim := statementTextSimilarity(r, t); sim >= statementNearMinSimilarity {
				near = append(near, candidate{i, j, dd, sim})
			}
		}
	}

	sort.SliceStable(exact, func(a, b int) bool {
		if exact[a].dateDiff != exact[b].dateDiff {
			return exact[a].dateDiff < exact[b].dateDiff
		}
		return exact[a].similarity > exact[b].similarity
	})
	assign(exact, model.StatementMatchExact)

	sort.SliceStable(near, func(a, b int) bool {
		if near[a].similarity != near[b].similarity {
			return near[a].similarity > near[b].similarity
		}
		return near[a].dateDiff < near[b].dateDiff
	})
	assign(near, model.StatementMatchAmountDiffers)

	for i, r := range rows {
		if !rowTaken[i] {
			missing = append(missing, r)
		}
	}
	for j, t := range txns {
		if txnTaken[j] || used[t.ID] {
			continue
		}
		d := ledgerDate(t.Date)
		if (periodStart == "" || d >= periodStart) && (periodEnd == "" || d <= periodEnd) {
			ledgerOnly = append(ledgerOnly, t)
		}
	}

	sort.SliceStable(matched, func(a, b int) bool { return matched[a].Row.Date < matched[b].Row.Date })
	if matched == nil {
		matched = []model.StatementMatch{}
	}
	if missing == nil {
		missing = []model.StatementRow{}
	}
	if ledgerOnly == nil {
		ledgerOnly = []model.StatementLedgerTxn{}
	}
	return matched, missing, ledgerOnly
}

// linkedMatches pairs the rows the user linked with their transactions and
// marks both taken. Rows sharing a transaction are one match: Row and
// OtherRows, Transaction and Others, compared in total.
func linkedMatches(
	rows []model.StatementRow,
	txns []model.StatementLedgerTxn,
	rowTaken, txnTaken []bool,
	used map[uuid.UUID]bool,
) []model.StatementMatch {
	txnIndex := make(map[uuid.UUID]int, len(txns))
	for j, t := range txns {
		txnIndex[t.ID] = j
	}
	picks := make([][]int, len(rows))
	owner := map[int]int{} // transaction → first row naming it
	parent := make([]int, len(rows))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		if parent[i] != i {
			parent[i] = find(parent[i])
		}
		return parent[i]
	}
	for i, r := range rows {
		for _, id := range r.LinkedTransactionIDs {
			j, ok := txnIndex[id]
			if !ok || txnTaken[j] || slices.Contains(picks[i], j) {
				continue
			}
			picks[i] = append(picks[i], j)
			if o, seen := owner[j]; seen {
				parent[find(i)] = find(o)
			} else {
				owner[j] = i
			}
		}
	}

	var out []model.StatementMatch
	done := map[int]bool{}
	for i := range rows {
		if len(picks[i]) == 0 || done[find(i)] {
			continue
		}
		root := find(i)
		done[root] = true
		var groupRows []int
		var groupTxns []int
		for k := i; k < len(rows); k++ {
			if len(picks[k]) == 0 || find(k) != root {
				continue
			}
			groupRows = append(groupRows, k)
			for _, j := range picks[k] {
				if !slices.Contains(groupTxns, j) {
					groupTxns = append(groupTxns, j)
				}
			}
		}
		m := model.StatementMatch{Row: rows[i], Transaction: txns[groupTxns[0]], Linked: true}
		rowTotal, txnTotal := 0.0, 0.0
		for n, k := range groupRows {
			rowTaken[k] = true
			rowTotal += rows[k].SignedAmount()
			if n > 0 {
				m.OtherRows = append(m.OtherRows, rows[k])
			}
		}
		for n, j := range groupTxns {
			txnTaken[j] = true
			used[txns[j].ID] = true
			txnTotal += txns[j].Amount
			if n > 0 {
				m.Others = append(m.Others, txns[j])
			}
		}
		if dd := absDayDiff(m.Row.Date, m.Transaction.Date); dd >= 0 {
			m.DateDiffDays = dd
		}
		m.Kind = model.StatementMatchExact
		if diff := roundCents(rowTotal - txnTotal); math.Abs(diff) >= amountEpsilon {
			m.Kind = model.StatementMatchAmountDiffers
			m.Difference = diff
		}
		out = append(out, m)
	}
	return out
}

func hasRef(refs []string, ref string) bool {
	for _, r := range refs {
		if strings.EqualFold(strings.TrimSpace(r), ref) {
			return true
		}
	}
	return false
}

// ledgerDate normalises a scanned DATE to YYYY-MM-DD.
func ledgerDate(d string) string {
	if len(d) > 10 {
		return d[:10]
	}
	return d
}

func absDayDiff(a, b string) int {
	ta, err := time.Parse("2006-01-02", ledgerDate(a))
	if err != nil {
		return -1
	}
	tb, err := time.Parse("2006-01-02", ledgerDate(b))
	if err != nil {
		return -1
	}
	days := int(math.Round(ta.Sub(tb).Hours() / 24))
	if days < 0 {
		days = -days
	}
	return days
}

// statementTextSimilarity scores 0..1 how well a statement row's text agrees
// with a ledger transaction's payee and note. Bank narrations glue words
// together ("MC DONALDSPUNE"), so a payee contained in the narration once
// spaces are removed counts as a full match; otherwise it is the share of the
// shorter side's words found in the other.
func statementTextSimilarity(r model.StatementRow, t model.StatementLedgerTxn) float64 {
	rowText := r.Description + " " + r.Payee
	ledgerText := t.PayeeName + " " + t.Note

	rowCompact := compactAlnum(rowText)
	if p := compactAlnum(t.PayeeName); len(p) >= 4 && strings.Contains(rowCompact, p) {
		return 1
	}
	if p := compactAlnum(r.Payee); len(p) >= 4 && strings.Contains(compactAlnum(ledgerText), p) {
		return 1
	}

	a, b := wordSet(rowText), wordSet(ledgerText)
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	common := 0
	for w := range a {
		if b[w] {
			common++
		}
	}
	return float64(common) / float64(min(len(a), len(b)))
}

func compactAlnum(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func wordSet(s string) map[string]bool {
	words := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if len(w) >= 3 && !isAllDigits(w) {
			words[w] = true
		}
	}
	return words
}

func isAllDigits(s string) bool {
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func roundCents(v float64) float64 {
	return math.Round(v*100) / 100
}
