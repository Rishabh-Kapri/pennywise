package service

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// stmtMoney writes an amount the Indian way, "Rs 1,23,456.78"; the core
// fonts have no rupee sign.
func stmtMoney(v float64) string {
	neg := v < 0
	cents := int64(math.Round(math.Abs(v) * 100))
	whole, frac := cents/100, cents%100
	s := strconv.FormatInt(whole, 10)
	if len(s) > 3 {
		head, tail := s[:len(s)-3], s[len(s)-3:]
		groups := []string{}
		for len(head) > 2 {
			groups = append([]string{head[len(head)-2:]}, groups...)
			head = head[:len(head)-2]
		}
		if head != "" {
			groups = append([]string{head}, groups...)
		}
		s = strings.Join(groups, ",") + "," + tail
	}
	out := fmt.Sprintf("Rs %s.%02d", s, frac)
	if neg {
		return "-" + out
	}
	return out
}

func stmtOptionalMoney(v *float64) string {
	if v == nil {
		return ""
	}
	return stmtMoney(*v)
}

func stmtInt(v int) string {
	return strings.TrimSuffix(strings.Replace(stmtMoney(float64(v)), "Rs ", "", 1), ".00")
}

// stmtDay is "5 Mar 2026" for a YYYY-MM-DD date; anything else is kept.
func stmtDay(d string) string {
	return stmtFormatDay(d, "2 Jan 2006")
}

func stmtFormatDay(d, layout string) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return d
	}
	return t.Format(layout)
}
