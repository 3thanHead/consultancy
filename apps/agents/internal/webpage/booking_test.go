package webpage

import (
	"slices"
	"testing"
)

func TestOnlineBooking(t *testing.T) {
	for name, tt := range map[string]struct {
		page string
		want []string
	}{
		"a widget's script":        {`<p>Call us</p><script src="https://Scheduler.ServiceTitan.com/v1.js"></script>`, []string{"uses ServiceTitan"}},
		"a link to a booking site": {`<a href="https://calendly.com/acme">Pick a time</a>`, []string{"uses Calendly"}},
		"a button, said twice":     {`<button><span>Book An</span> Appointment</button><a href="/book">BOOK AN APPOINTMENT</a>`, []string{`button "Book An Appointment"`}},
		"schedule now":             {`<a href="#"> Schedule  Now </a>`, []string{`button "Schedule Now"`}},
		"a link that dials":        {`<a class="b" href="tel:5551234">Schedule Service</a>`, nil},
		"words outside a link":     {`<h2>Book An Appointment</h2><p>Schedule service by phone.</p>`, nil},
		"other links":              {`<a href="/books">Book</a><a href="/about">Our schedule</a><a href="/q">Schedule of fees</a>`, nil},
		"nothing":                  {``, nil},
	} {
		if got := OnlineBooking([]byte(tt.page)); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %q, want %q", name, got, tt.want)
		}
	}
}
