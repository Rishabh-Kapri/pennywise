package statementcheck

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// Difference is one row read with something other than what the bank exported.
type Difference struct {
	Bank sharedModel.StatementRow `json:"bank"`
	Read sharedModel.StatementRow `json:"read"`
	// Wrong names the fields: date, amount, direction, balance or points.
	Wrong []string `json:"wrong"`
}

// Comparison is a reading of a statement beside the bank's own export of it.
type Comparison struct {
	Rows  int `json:"rows"`  // in the bank's export
	Right int `json:"right"` // read with the same date, amount, direction, balance and points
	// Wrong rows were read, but not right. Missing ones weren't read at all, and
	// Extra ones aren't the bank's.
	Wrong   []Difference               `json:"wrong"`
	Missing []sharedModel.StatementRow `json:"missing"`
	Extra   []sharedModel.StatementRow `json:"extra"`
	// PointsUnread is on how many rows the export has reward points when the
	// reading has none at all. The PDF may not print them, so no row is wrong
	// for it.
	PointsUnread int `json:"pointsUnread,omitempty"`
	// The first and last day of each, to see an export of another period.
	BankFrom string `json:"bankFrom,omitempty"`
	BankTo   string `json:"bankTo,omitempty"`
	ReadFrom string `json:"readFrom,omitempty"`
	ReadTo   string `json:"readTo,omitempty"`
}

const (
	// sameMoney is less than any real difference between two amounts.
	sameMoney = 0.005
	// alikeText is how much of two descriptions must agree to be one payment.
	alikeText = 0.5
	// nearDays is how far a misread date may be from the right one when nothing
	// but the amount says that two rows are the same.
	nearDays = 3
)

// Compare pairs the rows of a reading with those of the bank's export, which is
// taken as right. Descriptions only help to pair rows: the two files word and
// cut them differently, so they aren't counted as wrong.
func Compare(bank, read sharedModel.StatementExtractResponse) Comparison {
	theirs, ours := rowsOf(bank), rowsOf(read)
	out := Comparison{Rows: len(theirs), Wrong: []Difference{}, Missing: []sharedModel.StatementRow{}, Extra: []sharedModel.StatementRow{}}
	out.BankFrom, out.BankTo = period(theirs)
	out.ReadFrom, out.ReadTo = period(ours)

	// Points count only when both files give them.
	bankPoints, readPoints := withPoints(theirs), withPoints(ours)
	if readPoints == 0 {
		out.PointsUnread = bankPoints
	}
	comparePoints := bankPoints > 0 && readPoints > 0

	type pair struct{ bank, read, score, apart int }
	var pairs []pair
	words := make([]map[string]bool, len(ours))
	for i, r := range ours {
		words[i] = pieces(r.Description)
	}
	for b, want := range theirs {
		wanted := pieces(want.Description)
		for r, got := range ours {
			if score := likeness(want, got, share(wanted, words[r])); score > 0 {
				pairs = append(pairs, pair{b, r, score, max(b-r, r-b)})
			}
		}
	}
	// The surest first. Equal payments of one day pair in the files' order.
	slices.SortStableFunc(pairs, func(x, y pair) int {
		return cmp.Or(y.score-x.score, x.apart-y.apart, x.bank-y.bank, x.read-y.read)
	})
	paired, used := make([]int, len(theirs)), make([]bool, len(ours))
	for i := range paired {
		paired[i] = -1
	}
	for _, p := range pairs {
		if paired[p.bank] < 0 && !used[p.read] {
			paired[p.bank], used[p.read] = p.read, true
		}
	}
	for b, r := range paired {
		if r < 0 {
			out.Missing = append(out.Missing, theirs[b])
			continue
		}
		wrong := differs(theirs[b], ours[r])
		if comparePoints && pointsOf(theirs[b]) != pointsOf(ours[r]) {
			wrong = append(wrong, "points")
		}
		if len(wrong) > 0 {
			out.Wrong = append(out.Wrong, Difference{Bank: theirs[b], Read: ours[r], Wrong: wrong})
		} else {
			out.Right++
		}
	}
	for r, row := range ours {
		if !used[r] {
			out.Extra = append(out.Extra, row)
		}
	}
	return out
}

// rowsOf leaves out rows of no amount, which an export drops too.
func rowsOf(res sharedModel.StatementExtractResponse) []sharedModel.StatementRow {
	var out []sharedModel.StatementRow
	for _, s := range res.Sections {
		for _, r := range s.Rows {
			if r.Amount != 0 {
				out = append(out, r)
			}
		}
	}
	return out
}

func period(rows []sharedModel.StatementRow) (from, to string) {
	for _, r := range rows {
		if _, err := time.Parse(time.DateOnly, r.Date); err != nil {
			continue
		}
		if from == "" || r.Date < from {
			from = r.Date
		}
		to = max(to, r.Date)
	}
	return from, to
}

func differs(bank, read sharedModel.StatementRow) []string {
	var wrong []string
	if bank.Date != read.Date {
		wrong = append(wrong, "date")
	}
	if !same(bank.Amount, read.Amount) {
		wrong = append(wrong, "amount")
	}
	if bank.Direction != read.Direction {
		wrong = append(wrong, "direction")
	}
	// Many PDFs print no balance on each row, so only two different ones count.
	if bank.Balance != nil && read.Balance != nil && !same(*bank.Balance, *read.Balance) {
		wrong = append(wrong, "balance")
	}
	return wrong
}

// pointsOf takes none printed and zero as the same.
func pointsOf(r sharedModel.StatementRow) int {
	if r.RewardPoints == nil {
		return 0
	}
	return *r.RewardPoints
}

func withPoints(rows []sharedModel.StatementRow) (n int) {
	for _, r := range rows {
		if pointsOf(r) != 0 {
			n++
		}
	}
	return n
}

func same(a, b float64) bool { return math.Abs(a-b) < sameMoney }

// likeness is how sure two rows are the same payment, 0 when they aren't.
func likeness(bank, read sharedModel.StatementRow, text float64) int {
	date, amount := bank.Date == read.Date, same(bank.Amount, read.Amount)
	balance := bank.Balance != nil && read.Balance != nil && same(*bank.Balance, *read.Balance)
	switch {
	case amount && (date || balance || text >= alikeText || daysApart(bank.Date, read.Date) <= nearDays):
	case date && text >= alikeText:
	case balance && (date || text >= alikeText):
	default:
		return 0
	}
	score := 1 + int(math.Round(text*20))
	for _, s := range []struct {
		yes  bool
		much int
	}{{amount, 40}, {balance, 30}, {date, 25}, {bank.Direction == read.Direction, 10}} {
		if s.yes {
			score += s.much
		}
	}
	return score
}

func daysApart(a, b string) int {
	x, errX := time.Parse(time.DateOnly, a)
	y, errY := time.Parse(time.DateOnly, b)
	if errX != nil || errY != nil {
		return math.MaxInt
	}
	return int(math.Abs(x.Sub(y).Hours()) / 24)
}

// pieces are the runs of three letters or digits in a description, so that one
// cut short or broken over lines is still like the whole.
func pieces(text string) map[string]bool {
	kept := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, text)
	out, runes := map[string]bool{}, []rune(kept)
	for i := 0; i+3 <= len(runes); i++ {
		out[string(runes[i:i+3])] = true
	}
	return out
}

// share is how much of the shorter description is in the other.
func share(a, b map[string]bool) float64 {
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(a) == 0 {
		return 0
	}
	in := 0
	for piece := range a {
		if b[piece] {
			in++
		}
	}
	return float64(in) / float64(len(a))
}
