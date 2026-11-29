package reports

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Money is an integer-cents amount. Every monetary value in the app is an
// int64 of cents; this type exists only to format it consistently.
type Money int64

// Fmt renders cents as "1,234.56" in the given currency symbol. Negative
// amounts get a leading minus rather than accounting parentheses, because the
// user reads these on screen as often as on paper.
func Fmt(cents int64, symbol string) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	whole := cents / 100
	frac := cents % 100
	s := groupThousands(whole)
	out := symbol + s + "." + fmt.Sprintf("%02d", frac)
	if neg {
		out = "-" + out
	}
	return out
}

// FmtParen is the accounting convention: negatives in parentheses. Used inside
// statement tables where a minus sign can be mistaken for a dash.
func FmtParen(cents int64, symbol string) string {
	if cents < 0 {
		return "(" + Fmt(-cents, symbol) + ")"
	}
	return Fmt(cents, symbol)
}

// groupThousands inserts commas into a non-negative integer.
func groupThousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	lead := len(s) % 3
	if lead > 0 {
		b.WriteString(s[:lead])
		if len(s) > lead {
			b.WriteString(",")
		}
	}
	for i := lead; i < len(s); i += 3 {
		b.WriteString(s[i : i+3])
		if i+3 < len(s) {
			b.WriteString(",")
		}
	}
	return b.String()
}

// FmtPct renders a rate.
func FmtPct(v float64) string {
	return strconv.FormatFloat(v, 'f', 1, 64) + "%"
}

// ---------------------------------------------------------------------------
// Dates
// ---------------------------------------------------------------------------

// ParseDate accepts YYYY-MM-DD and returns the zero time when blank or bad.
func ParseDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{"2006-01-02", "2006-1-2", time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// Day formats a date string for a document, passing through what it cannot
// parse so a typo is visible rather than silently dropped.
func Day(s string) string {
	if t, ok := ParseDate(s); ok {
		return t.Format("2 Jan 2006")
	}
	if s == "" {
		return "—"
	}
	return s
}

// MonthKey returns the YYYY-MM bucket of a date string.
func MonthKey(s string) string {
	if t, ok := ParseDate(s); ok {
		return t.Format("2006-01")
	}
	return ""
}

// MonthStart returns the first of the month for a YYYY-MM key.
func MonthStart(key string) (time.Time, bool) {
	t, err := time.Parse("2006-01", key)
	return t, err == nil
}

// MonthLabel renders "2025-03" as "Mar 2025".
func MonthLabel(key string) string {
	if t, ok := MonthStart(key); ok {
		return t.Format("Jan 2006")
	}
	return key
}

// MonthRange lists the YYYY-MM keys from `from` to `to` inclusive.
func MonthRange(from, to string) []string {
	f, ok1 := MonthStart(from)
	t, ok2 := MonthStart(to)
	if !ok1 || !ok2 || t.Before(f) {
		return nil
	}
	var out []string
	for cur := f; !cur.After(t); cur = cur.AddDate(0, 1, 0) {
		out = append(out, cur.Format("2006-01"))
	}
	return out
}

// DaysBetween returns whole days from a to b (b - a).
func DaysBetween(a, b string) int {
	ta, ok1 := ParseDate(a)
	tb, ok2 := ParseDate(b)
	if !ok1 || !ok2 {
		return 0
	}
	return int(tb.Sub(ta).Hours() / 24)
}

// Period is a reporting window with a human label.
type Period struct {
	From  string // YYYY-MM-DD, inclusive
	To    string // YYYY-MM-DD, inclusive
	Label string
}

// Contains reports whether a date string falls inside the period.
func (p Period) Contains(date string) bool {
	if date == "" {
		return false
	}
	if p.From != "" && date < p.From {
		return false
	}
	if p.To != "" && date > p.To {
		return false
	}
	return true
}

// Describe renders "1 Jan 2025 – 31 Dec 2025" for document subtitles.
func (p Period) Describe() string {
	switch {
	case p.From != "" && p.To != "":
		return Day(p.From) + " – " + Day(p.To)
	case p.From != "":
		return "from " + Day(p.From)
	case p.To != "":
		return "to " + Day(p.To)
	default:
		return "all time"
	}
}

// YearPeriod builds 1 Jan – 31 Dec for a year.
func YearPeriod(year int) Period {
	return Period{
		From:  fmt.Sprintf("%04d-01-01", year),
		To:    fmt.Sprintf("%04d-12-31", year),
		Label: fmt.Sprintf("Year %d", year),
	}
}

// MonthPeriod builds a full calendar month from a YYYY-MM key.
func MonthPeriod(key string) Period {
	t, ok := MonthStart(key)
	if !ok {
		return Period{Label: key}
	}
	end := t.AddDate(0, 1, -1)
	return Period{
		From:  t.Format("2006-01-02"),
		To:    end.Format("2006-01-02"),
		Label: t.Format("January 2006"),
	}
}

// QuarterPeriod builds the quarter containing the month key.
func QuarterPeriod(key string) Period {
	t, ok := MonthStart(key)
	if !ok {
		return Period{Label: key}
	}
	q := (int(t.Month())-1)/3 + 1
	start := time.Date(t.Year(), time.Month((q-1)*3+1), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 3, -1)
	return Period{
		From:  start.Format("2006-01-02"),
		To:    end.Format("2006-01-02"),
		Label: fmt.Sprintf("Q%d %d", q, t.Year()),
	}
}

// ---------------------------------------------------------------------------
// Bucketing helpers
// ---------------------------------------------------------------------------

// CategoryTotal is a category with a summed amount.
type CategoryTotal struct {
	Category string `json:"category"`
	Cents    int64  `json:"cents"`
	Count    int    `json:"count"`
}

// TotalsBy sums cents per category from an iterator, sorted by magnitude
// descending so the biggest line item is always first.
func TotalsBy(keys []string, cents []int64) []CategoryTotal {
	agg := map[string]*CategoryTotal{}
	for i, k := range keys {
		if k == "" {
			k = "Uncategorised"
		}
		a, ok := agg[k]
		if !ok {
			a = &CategoryTotal{Category: k}
			agg[k] = a
		}
		a.Cents += cents[i]
		a.Count++
	}
	out := make([]CategoryTotal, 0, len(agg))
	for _, a := range agg {
		out = append(out, *a)
	}
	sort.Slice(out, func(i, j int) bool {
		ai, aj := out[i].Cents, out[j].Cents
		if ai < 0 {
			ai = -ai
		}
		if aj < 0 {
			aj = -aj
		}
		if ai != aj {
			return ai > aj
		}
		return out[i].Category < out[j].Category
	})
	return out
}

// Sum adds a slice.
func Sum(vals []int64) int64 {
	var t int64
	for _, v := range vals {
		t += v
	}
	return t
}
