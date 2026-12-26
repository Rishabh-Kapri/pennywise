// Package datetext finds the dates written in a bank message or a bill, without
// a model. Numeric dates are day first, as banks here write them.
package datetext

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Date is a date as written. Year is 0 when it was left out.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

const month = `(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*`

var (
	dateRe = regexp.MustCompile(`(?i)\b(20\d{2})[-/](\d{1,2})[-/](\d{1,2})` +
		`|\b(\d{1,2})[-/.](\d{1,2})[-/.](20\d{2}|\d{2})\b` +
		`|\b(\d{1,2})(?:st|nd|rd|th)?[-/ ,]{0,2}` + month + `(?:[-/ ,.']{1,3}(20\d{2}|\d{2})\b)?` +
		`|\b` + month + `\.? (\d{1,2})(?:st|nd|rd|th)?\b(?:,? (20\d{2})\b)?`)
	months = "janfebmaraprmayjunjulaugsepoctnovdec"
)

// Find returns the dates in text, in order.
func Find(text string) []Date {
	var out []Date
	for _, m := range dateRe.FindAllStringSubmatchIndex(text, -1) {
		part := func(g int) string {
			if m[2*g] < 0 {
				return ""
			}
			return text[m[2*g]:m[2*g+1]]
		}
		var d Date
		switch {
		case part(1) != "":
			d = numeric(part(1), part(2), part(3))
		case part(4) != "":
			d = numeric(part(6), part(5), part(4))
			if d.Month > 12 && d.Day <= 12 {
				d.Month, d.Day = time.Month(d.Day), int(d.Month)
			}
		case part(7) != "":
			year := part(9)
			// In "24 Dec 19:12" the 19 is an hour.
			if len(year) == 2 && m[1] < len(text) && text[m[1]] == ':' {
				year = ""
			}
			d = numeric(year, strconv.Itoa(monthNumber(part(8))), part(7))
		default:
			d = numeric(part(12), strconv.Itoa(monthNumber(part(10))), part(11))
		}
		if d.Month >= 1 && d.Month <= 12 && d.Day >= 1 && d.Day <= 31 {
			out = append(out, d)
		}
	}
	return out
}

func numeric(year, month, day string) Date {
	y, _ := strconv.Atoi(year)
	m, _ := strconv.Atoi(month)
	d, _ := strconv.Atoi(day)
	if y > 0 && y < 100 {
		y += 2000
	}
	return Date{Year: y, Month: time.Month(m), Day: d}
}

func monthNumber(name string) int {
	return strings.Index(months, strings.ToLower(name))/3 + 1
}

// Is reports whether d is t's day. A date without a year matches any year.
func (d Date) Is(t time.Time) bool {
	return d.Day == t.Day() && d.Month == t.Month() && (d.Year == 0 || d.Year == t.Year())
}

// Contradicts reports whether text gives dates and none of them is t's.
func Contradicts(text string, t time.Time) bool {
	dates := Find(text)
	for _, d := range dates {
		if d.Is(t) {
			return false
		}
	}
	return len(dates) > 0
}
