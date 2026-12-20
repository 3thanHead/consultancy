package webpage

import "regexp"

var (
	emailPattern = regexp.MustCompile(`(?i)[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}`)
	// A phone number: an optional +, then 7 or more digits with spaces,
	// dots, dashes or brackets between them.
	phonePattern = regexp.MustCompile(`\+?\(?\d[\d\s().\-]{5,}\d`)
)

// Redact removes email addresses and phone numbers from text before it is
// sent to the model, which may keep and review what it's sent (#521).
func Redact(text string) string {
	text = emailPattern.ReplaceAllString(text, "[email removed]")
	return phonePattern.ReplaceAllStringFunc(text, func(m string) string {
		digits := 0
		for _, r := range m {
			if r >= '0' && r <= '9' {
				digits++
			}
		}
		if digits < 7 { // a year, a price or a short number: keep it
			return m
		}
		return "[phone removed]"
	})
}
