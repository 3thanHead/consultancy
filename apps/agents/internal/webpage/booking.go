package webpage

import (
	"bytes"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// bookingTools are online booking and scheduling services, by a piece of
// the address their widget or link has in a page's HTML. A widget is often
// the only sign of online booking: its text isn't in the page.
var bookingTools = []struct{ mark, name string }{
	{"scheduler.servicetitan.com", "ServiceTitan"},
	{"schedulengine", "Schedule Engine"},
	{"housecallpro.com", "Housecall Pro"},
	{"clienthub.getjobber.com", "Jobber"},
	{"calendly.com", "Calendly"},
	{"acuityscheduling.com", "Acuity Scheduling"},
	{"squareup.com/appointments", "Square Appointments"},
	{"book.squareup.com", "Square Appointments"},
	{"setmore.com", "Setmore"},
	{"simplybook.", "SimplyBook"},
	{"mindbodyonline.com", "Mindbody"},
	{"vagaro.com", "Vagaro"},
	{"booksy.com", "Booksy"},
	{"fresha.com", "Fresha"},
	{"zocdoc.com", "Zocdoc"},
	{"nexhealth.com", "NexHealth"},
	{"localmed.com", "LocalMed"},
	{"opentable.com", "OpenTable"},
	{"resy.com", "Resy"},
}

// bookingLabel matches the words on a link or button that books online.
var bookingLabel = regexp.MustCompile(`(?i)^(book|schedule|reserve)( (an?|your|my))?( (appointment|service|visit|consultation|table|repair|estimate))?( (now|online|today))?$`)

// maxBookingSigns caps how many signs a page reports.
const maxBookingSigns = 5

// OnlineBooking lists the signs in a page's HTML that customers can book
// online: the booking services it loads or links to, and links and buttons
// that say so ("Book An Appointment"). Links that only dial a phone number
// don't count. None found doesn't prove there's no online booking.
func OnlineBooking(page []byte) []string {
	var signs []string
	seen := map[string]bool{}
	add := func(s string) {
		if key := strings.ToLower(s); !seen[key] && len(signs) < maxBookingSigns {
			seen[key] = true
			signs = append(signs, s)
		}
	}
	lower := bytes.ToLower(page)
	for _, t := range bookingTools {
		if bytes.Contains(lower, []byte(t.mark)) {
			add("uses " + t.name)
		}
	}

	z := html.NewTokenizer(bytes.NewReader(page))
	open, label := "", "" // the link or button being read, and its words
	for {
		switch z.Next() {
		case html.ErrorToken:
			return signs
		case html.StartTagToken:
			name, hasAttr := z.TagName()
			if tag := string(name); (tag == "a" || tag == "button") && !(hasAttr && dials(z)) {
				open, label = tag, ""
			}
		case html.TextToken:
			if open != "" && len(label) < 100 {
				label += " " + string(z.Text())
			}
		case html.EndTagToken:
			if name, _ := z.TagName(); open != "" && string(name) == open {
				// Only words that say more than "book" or "schedule".
				if l := strings.Join(strings.Fields(label), " "); strings.Contains(l, " ") && bookingLabel.MatchString(l) {
					add(`button "` + l + `"`)
				}
				open = ""
			}
		}
	}
}

// dials says if the tag's link is a phone number.
func dials(z *html.Tokenizer) bool {
	for {
		key, val, more := z.TagAttr()
		if string(key) == "href" && strings.HasPrefix(strings.ToLower(strings.TrimSpace(string(val))), "tel:") {
			return true
		}
		if !more {
			return false
		}
	}
}
