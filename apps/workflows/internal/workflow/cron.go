package workflow

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// cron is a parsed 5-field cron expression: minute, hour, day of month,
// month and day of week, matched in UTC. Each field is *, a number, a range
// (1-5), a step (*/15 or 1-30/5) or a comma-separated list of those. As in
// standard cron, when both the day of month and the day of week are
// restricted, a time matching either one matches.
type cron struct {
	minute, hour, dom, month, dow uint64 // bit n set: value n matches
	domAny, dowAny                bool
}

var cronFields = []struct {
	name     string
	min, max int
}{
	{"minute", 0, 59},
	{"hour", 0, 23},
	{"day of month", 1, 31},
	{"month", 1, 12},
	{"day of week", 0, 7}, // 0 and 7 are both Sunday
}

func parseCron(s string) (cron, error) {
	parts := strings.Fields(s)
	if len(parts) != len(cronFields) {
		return cron{}, fmt.Errorf("cron %q: want 5 fields (minute hour day-of-month month day-of-week), got %d", s, len(parts))
	}
	var bits [5]uint64
	for i, f := range cronFields {
		b, err := parseCronField(parts[i], f.min, f.max)
		if err != nil {
			return cron{}, fmt.Errorf("cron %q: %s: %w", s, f.name, err)
		}
		bits[i] = b
	}
	if bits[4]&(1<<7) != 0 {
		bits[4] |= 1 // 7 is Sunday too
	}
	return cron{
		minute: bits[0], hour: bits[1], dom: bits[2], month: bits[3], dow: bits[4],
		domAny: parts[2] == "*", dowAny: parts[4] == "*",
	}, nil
}

func parseCronField(field string, min, max int) (uint64, error) {
	var bits uint64
	for _, part := range strings.Split(field, ",") {
		rng, step, hasStep := strings.Cut(part, "/")
		lo, hi := min, max
		switch {
		case rng == "*":
		case strings.Contains(rng, "-"):
			a, b, _ := strings.Cut(rng, "-")
			var err error
			if lo, err = cronNumber(a, min, max); err != nil {
				return 0, err
			}
			if hi, err = cronNumber(b, min, max); err != nil {
				return 0, err
			}
			if lo > hi {
				return 0, fmt.Errorf("%q: the range is backwards", part)
			}
		default:
			n, err := cronNumber(rng, min, max)
			if err != nil {
				return 0, err
			}
			if hasStep {
				return 0, fmt.Errorf("%q: a step needs * or a range, such as */5 or 0-30/5", part)
			}
			lo, hi = n, n
		}
		by := 1
		if hasStep {
			n, err := strconv.Atoi(step)
			if err != nil || n < 1 {
				return 0, fmt.Errorf("%q: the step must be a positive number", part)
			}
			by = n
		}
		for v := lo; v <= hi; v += by {
			bits |= 1 << v
		}
	}
	return bits, nil
}

func cronNumber(s string, min, max int) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("%q isn't a number", s)
	}
	if n < min || n > max {
		return 0, fmt.Errorf("%d is outside %d-%d", n, min, max)
	}
	return n, nil
}

// matches reports whether the minute t is in falls on the schedule.
func (c cron) matches(t time.Time) bool {
	t = t.UTC()
	has := func(bits uint64, v int) bool { return bits&(1<<v) != 0 }
	if !has(c.minute, t.Minute()) || !has(c.hour, t.Hour()) || !has(c.month, int(t.Month())) {
		return false
	}
	dom, dow := has(c.dom, t.Day()), has(c.dow, int(t.Weekday()))
	switch {
	case c.domAny && c.dowAny:
		return true
	case c.domAny:
		return dow
	case c.dowAny:
		return dom
	}
	return dom || dow
}
