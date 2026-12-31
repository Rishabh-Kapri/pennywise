// Package figures checks the amounts in an answer against what the model was
// given. The prompt says every figure must come from a tool, but nothing else
// makes a model keep to that, and an invented amount looks like any other.
package figures

import (
	"bytes"
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// amount is one written in an answer, in paise.
type amount struct {
	text string
	// value may be off by up to slack: people round, and say "about".
	value, slack int64
}

var (
	written = regexp.MustCompile(`(?i)(?:₹|\brs\.?|\binr)\s*[-−]?\s*(\d[\d,]*(?:\.\d+)?)(?:\s*(k|lakhs?|lacs?|crores?|cr)\b)?`)
	roughly = regexp.MustCompile(`(?i)(?:about|around|roughly|nearly|almost|approximately|approx\.?|close to|over|under|~|≈)[\s*_]*$`)
	dates   = regexp.MustCompile(`\d{4}-\d{2}(?:-\d{2})?(?:T[\d:.]+Z?)?`)
	numbers = regexp.MustCompile(`\d+(?:,\d+)*(?:\.\d+)?`)
)

var units = map[string]float64{"": 1, "k": 1e3, "l": 1e5, "c": 1e7}

// Given are the numbers a model was given to answer with.
type Given struct{ values []int64 }

// Add reads the numbers in text: a tool's JSON, a question or an earlier answer.
func (g *Given) Add(text string) {
	d := json.NewDecoder(strings.NewReader(text))
	d.UseNumber()
	var value any
	if trimmed := bytes.TrimSpace([]byte(text)); len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') && d.Decode(&value) == nil {
		g.addJSON(value)
	} else {
		g.addText(text)
	}
}

func (g *Given) addJSON(value any) {
	switch v := value.(type) {
	case map[string]any:
		for _, item := range v {
			g.addJSON(item)
		}
	case []any:
		for _, item := range v {
			g.addJSON(item)
		}
	case json.Number:
		if n, err := v.Float64(); err == nil {
			g.values = append(g.values, paise(n))
		}
	case string:
		g.addText(v)
	}
}

func (g *Given) addText(text string) {
	for _, a := range amounts(text) { // "₹1.5 lakh" is more than its digits
		g.values = append(g.values, a.value)
	}
	for _, n := range numbers.FindAllString(dates.ReplaceAllString(text, " "), -1) {
		if v, err := strconv.ParseFloat(strings.ReplaceAll(n, ",", ""), 64); err == nil {
			g.values = append(g.values, paise(v))
		}
	}
}

// Unsupported returns the amounts in answer, as written, that were neither
// given nor follow from given ones the answer names: their sum, difference, or
// share of a few months.
func (g *Given) Unsupported(answer string) []string {
	var known []amount // in the order they are written
	var open []amount
	for _, a := range amounts(answer) {
		if a.value == 0 || slices.ContainsFunc(g.values, a.is) {
			known = append(known, a)
		} else {
			open = append(open, a)
		}
	}
	var out []string
	for _, a := range open {
		if !follows(a, known) && !slices.Contains(out, a.text) {
			out = append(out, a.text)
		}
	}
	return out
}

func (a amount) is(value int64) bool {
	off := a.value - max(value, -value)
	return max(off, -off) <= a.slack
}

// maxShare is the most months or parts an amount is taken to be split over.
const maxShare = 12

func follows(a amount, known []amount) bool {
	for i, x := range known {
		for n := int64(2); n <= maxShare; n++ {
			if a.is(x.value/n) || a.is(x.value*n) {
				return true
			}
		}
		sum := x.value
		for j, y := range known[i+1:] {
			// Each part may itself have been rounded to the rupee.
			sum += y.value
			total := amount{value: a.value, slack: a.slack + int64(j+1)*50}
			if total.is(sum) || a.is(x.value-y.value) || a.is(x.value+y.value) {
				return true
			}
		}
	}
	return false
}

func amounts(text string) []amount {
	var out []amount
	for _, at := range written.FindAllStringSubmatchIndex(text, -1) {
		digits := strings.ReplaceAll(text[at[2]:at[3]], ",", "")
		n, err := strconv.ParseFloat(digits, 64)
		if err != nil {
			continue
		}
		unit := 1.0
		if at[4] >= 0 {
			unit = units[strings.ToLower(text[at[4]:at[4]+1])]
		}
		_, decimals, _ := strings.Cut(digits, ".")
		a := amount{text: strings.TrimSpace(text[at[0]:at[1]]), value: paise(n * unit)}
		switch {
		case unit > 1:
			a.slack = paise(unit * math.Pow10(-len(decimals)) / 2)
		case decimals == "":
			a.slack = 99 // to the rupee, up or down
			for _, place := range []int64{100_00, 1000_00} {
				// ₹12,000 for 12,034, but not ₹1,000 for 1,049.
				if a.value%place == 0 && a.value >= 20*place {
					a.slack = place / 2
				}
			}
		}
		if roughly.MatchString(text[:at[0]]) {
			a.slack = max(a.slack, a.value/20)
		}
		out = append(out, a)
	}
	return out
}

func paise(v float64) int64 { return int64(math.Round(math.Abs(v) * 100)) }
