package model

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// StatementTextKey is a statement line's text reduced to its lower-case
// letters, so the same line on another statement (other date, other
// reference) has the same key. "" when too little is left to tell lines
// apart. PastStatementChoices computes the same key in SQL.
func StatementTextKey(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		if r >= 'a' && r <= 'z' {
			b.WriteRune(r)
		}
	}
	if b.Len() < 6 {
		return ""
	}
	return b.String()
}

// statementTimeRe finds a clock time: "20:49", "20:49:05", "8:49 PM".
var statementTimeRe = regexp.MustCompile(`(?i)\b(\d{1,2}):(\d{2})(?::(\d{2}))?\s*([ap]\.?m\.?)?(?:\b|$)`)

// ParseStatementTime reads the first clock time in s ("06/08/2026| 20:49",
// "03/09/2026 04:45:49 PM") as "HH:MM" in 24 hours, or "" when s has none
// or it isn't a real time.
func ParseStatementTime(s string) string {
	m := statementTimeRe.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	h, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	if ampm := strings.ToLower(strings.ReplaceAll(m[4], ".", "")); ampm != "" {
		if h < 1 || h > 12 {
			return ""
		}
		if ampm == "pm" && h != 12 {
			h += 12
		} else if ampm == "am" && h == 12 {
			h = 0
		}
	}
	if h > 23 || min > 59 {
		return ""
	}
	return fmt.Sprintf("%02d:%02d", h, min)
}
