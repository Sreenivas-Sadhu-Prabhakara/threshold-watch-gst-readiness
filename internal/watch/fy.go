package watch

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// DateLayout is the only date format the tool reads or writes.
const DateLayout = "2006-01-02"

// ParseDate reads a YYYY-MM-DD date as a calendar day (UTC midnight, so day
// arithmetic never meets a daylight-saving edge).
func ParseDate(raw string) (time.Time, error) {
	t, err := time.Parse(DateLayout, strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a date in the form YYYY-MM-DD", raw)
	}
	return t, nil
}

// Day truncates a time to its calendar day, keeping the wall-clock date.
func Day(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// FY is an Indian financial year, named by the calendar year it starts in:
// FY 2025 runs from 1 April 2025 to 31 March 2026 and is written "2025-26".
type FY int

// FirstGSTYear is FY 2017-18, the year GST began (1 July 2017). The e-invoice
// test looks at "any preceding financial year from 2017-18 onwards".
const FirstGSTYear FY = 2017

// FYOf is the financial year a day falls in.
func FYOf(t time.Time) FY {
	if t.Month() >= time.April {
		return FY(t.Year())
	}
	return FY(t.Year() - 1)
}

// Start is 1 April of the year.
func (f FY) Start() time.Time { return time.Date(int(f), time.April, 1, 0, 0, 0, 0, time.UTC) }

// End is 31 March of the following year.
func (f FY) End() time.Time { return time.Date(int(f)+1, time.March, 31, 0, 0, 0, 0, time.UTC) }

// Days is the length of the year: 365, or 366 when it holds a 29 February.
func (f FY) Days() int { return daysBetween(f.Start(), f.End()) + 1 }

// String is the label used on GST returns and in the books: "2025-26".
func (f FY) String() string { return fmt.Sprintf("%d-%02d", int(f), (int(f)+1)%100) }

// ParseFY reads "2025-26" (or "2025") back to a financial year.
func ParseFY(raw string) (FY, error) {
	s := strings.TrimSpace(raw)
	head, tail, hasTail := strings.Cut(s, "-")
	year, err := strconv.Atoi(head)
	if err != nil || len(head) != 4 || year < 2000 || year > 2200 {
		return 0, fmt.Errorf("%q is not a financial year like 2025-26", raw)
	}
	f := FY(year)
	if hasTail && tail != fmt.Sprintf("%02d", (year+1)%100) && tail != strconv.Itoa(year+1) {
		return 0, fmt.Errorf("%q is not a financial year like 2025-26", raw)
	}
	return f, nil
}

func daysBetween(a, b time.Time) int {
	return int(Day(b).Sub(Day(a)).Hours() / 24)
}

func addDays(t time.Time, n int) time.Time { return Day(t).AddDate(0, 0, n) }

func fmtDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(DateLayout)
}
