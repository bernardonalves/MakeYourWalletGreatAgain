package budget

import (
	"fmt"
	"time"
)

const MonthLayout = "2006-01"

// ParseMonth checks a "YYYY-MM" string.
func ParseMonth(s string) (string, error) {
	t, err := time.Parse(MonthLayout, s)
	if err != nil {
		return "", fmt.Errorf("month must look like 2026-12: %w", err)
	}
	return t.Format(MonthLayout), nil
}

// AddMonths shifts a valid "YYYY-MM" month by n.
func AddMonths(month string, n int) string {
	t, _ := time.Parse(MonthLayout, month)
	return t.AddDate(0, n, 0).Format(MonthLayout)
}

// Bounds returns the first day of the month and the first day of the next, as dates.
func Bounds(month string) (start, end string) {
	return month + "-01", AddMonths(month, 1) + "-01"
}

// Label renders "2026-12" as "December 2026".
func Label(month string) string {
	t, _ := time.Parse(MonthLayout, month)
	return t.Format("January 2006")
}
