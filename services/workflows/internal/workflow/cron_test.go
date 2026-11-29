package workflow

import (
	"strings"
	"testing"
	"time"
)

func at(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestCronMatches(t *testing.T) {
	// 2026-11-30 is a Monday.
	cases := []struct {
		expr, time string
		want       bool
	}{
		{"* * * * *", "2026-11-30 13:07", true},
		{"*/15 * * * *", "2026-11-30 13:45", true},
		{"*/15 * * * *", "2026-11-30 13:46", false},
		{"0 9 * * 1-5", "2026-11-30 09:00", true},
		{"0 9 * * 1-5", "2026-11-29 09:00", false}, // Sunday
		{"0 0 * * 7", "2026-11-29 00:00", true},    // 7 is Sunday
		{"0 0 * * 0", "2026-11-29 00:00", true},
		{"30 2 1 * *", "2026-12-01 02:30", true},
		{"30 2 1 * *", "2026-12-02 02:30", false},
		{"0 12 1,15 6 *", "2026-06-15 12:00", true},
		{"0 12 1,15 6 *", "2026-07-15 12:00", false},
		{"0-30/10 8-9 * * *", "2026-11-30 09:20", true},
		{"0-30/10 8-9 * * *", "2026-11-30 09:40", false},
		// Both days restricted: either one matches.
		{"0 0 1 * 1", "2026-11-30 00:00", true}, // a Monday, not the 1st
		{"0 0 1 * 1", "2026-12-01 00:00", true}, // the 1st, a Tuesday
		{"0 0 1 * 1", "2026-12-02 00:00", false},
	}
	for _, c := range cases {
		cr, err := parseCron(c.expr)
		if err != nil {
			t.Fatalf("%q: %v", c.expr, err)
		}
		if got := cr.matches(at(c.time)); got != c.want {
			t.Errorf("%q at %s = %v, want %v", c.expr, c.time, got, c.want)
		}
	}
}

func TestCronMatchesInUTC(t *testing.T) {
	cr, _ := parseCron("0 9 * * *")
	nine := at("2026-11-30 09:00").In(time.FixedZone("UTC-5", -5*3600)) // 04:00 there
	if !cr.matches(nine) {
		t.Error("09:00 UTC, shown in another zone, should match 0 9 * * *")
	}
}

func TestCronRejects(t *testing.T) {
	cases := map[string]string{
		"* * * *":       "want 5 fields",
		"* * * * * *":   "want 5 fields",
		"60 * * * *":    "minute: 60 is outside 0-59",
		"* 24 * * *":    "hour: 24 is outside",
		"* * 0 * *":     "day of month: 0 is outside 1-31",
		"* * * 13 *":    "month: 13",
		"* * * * 8":     "day of week: 8",
		"*/0 * * * *":   "positive",
		"5/10 * * * *":  "a step needs * or a range",
		"30-10 * * * *": "backwards",
		"a * * * *":     "isn't a number",
		"* * * JAN *":   "isn't a number",
	}
	for expr, want := range cases {
		if _, err := parseCron(expr); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want %q", expr, err, want)
		}
	}
}
