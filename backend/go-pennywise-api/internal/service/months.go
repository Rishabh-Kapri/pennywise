package service

import (
	"time"
)

// normalizeMonthRange fills in defaults (endMonth = current month,
// startMonth = a defaultReportMonths window ending there) and rejects
// inverted ranges. Format validation happens in the handler.
func normalizeMonthRange(startMonth, endMonth string) (string, string, error) {
	if endMonth == "" {
		endMonth = time.Now().Format("2006-01")
	}
	if startMonth == "" {
		startMonth = addMonthsToKey(endMonth, -(defaultReportMonths - 1))
	}
	if startMonth > endMonth {
		return "", "", ErrInvalidReportRange
	}
	return startMonth, endMonth, nil
}

// monthBounds converts an inclusive month range into TEXT date bounds:
// startDate = first day of startMonth, endDateExcl = first day of the month
// after endMonth. Zero-padded ISO strings compare lexicographically.
func monthBounds(startMonth, endMonth string) (string, string) {
	return startMonth + "-01", addMonthsToKey(endMonth, 1) + "-01"
}

// addMonthsToKey shifts a "YYYY-MM" key by delta months (handles year
// rollover via time.AddDate).
func addMonthsToKey(monthKey string, delta int) string {
	t, err := time.Parse("2006-01", monthKey)
	if err != nil {
		return monthKey
	}
	return t.AddDate(0, delta, 0).Format("2006-01")
}

// monthRange returns every "YYYY-MM" key from start to end inclusive.
func monthRange(startMonth, endMonth string) []string {
	months := []string{}
	for m := startMonth; m <= endMonth; m = addMonthsToKey(m, 1) {
		months = append(months, m)
	}
	return months
}
