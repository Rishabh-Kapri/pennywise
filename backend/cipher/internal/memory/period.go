package memory

import (
	"strings"
	"time"
)

// PeriodNames are the periods Period knows.
var PeriodNames = []string{
	"today", "yesterday", "last_7_days", "last_30_days", "this_week", "last_week",
	"this_month", "last_month", "this_year", "last_year",
}

// Period is a named period's first and last day. Models get these wrong when
// they work them out themselves, so they name one instead. Weeks start on
// Monday. today is a day at midnight UTC.
func Period(name string, today time.Time) (from, to time.Time, ok bool) {
	day := func(n int) time.Time { return today.AddDate(0, 0, n) }
	monday := day(-(int(today.Weekday()) + 6) % 7)
	month := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	year := time.Date(today.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	switch strings.ToLower(name) {
	case "today":
		return today, today, true
	case "yesterday":
		return day(-1), day(-1), true
	case "last_7_days":
		return day(-6), today, true
	case "last_30_days":
		return day(-29), today, true
	case "this_week":
		return monday, today, true
	case "last_week":
		return monday.AddDate(0, 0, -7), monday.AddDate(0, 0, -1), true
	case "this_month":
		return month, today, true
	case "last_month":
		return month.AddDate(0, -1, 0), month.AddDate(0, 0, -1), true
	case "this_year":
		return year, today, true
	case "last_year":
		return year.AddDate(-1, 0, 0), year.AddDate(0, 0, -1), true
	}
	return from, to, false
}

// Day is t's calendar day where the person is, at midnight UTC like the dates
// it is compared with.
func Day(t time.Time, zone *time.Location) time.Time {
	y, m, d := t.In(zone).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
