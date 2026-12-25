package webpage

import (
	"strings"
	"testing"
)

func TestExtractText(t *testing.T) {
	page := `<html><head><title>Acme  Plumbing</title>
<meta name="description" content="Family plumbers in Dayton.">
<style>body{color:red}</style><script>var secret = "x";</script></head>
<body><nav>Home</nav><h1>We fix   pipes</h1><p>Call us today.</p><noscript>Enable JS</noscript>
<svg><text>logo</text></svg></body></html>`
	got, err := ExtractText(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	want := "Title: Acme Plumbing\nDescription: Family plumbers in Dayton.\nHome We fix pipes Call us today."
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestExtractTextIsCapped(t *testing.T) {
	got, err := ExtractText(strings.NewReader("<p>" + strings.Repeat("word ", 5000) + "</p>"))
	if err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(got)); n != maxTextRunes {
		t.Errorf("got %d runes, want %d", n, maxTextRunes)
	}
}

func TestRedact(t *testing.T) {
	in := "Email jane.doe+sales@acme-co.com or call (937) 555-0142, +44 20 7946 0958 or 555.123.4567. Founded 2015, from $1,200."
	got := Redact(in)
	for _, leaked := range []string{"jane.doe", "acme-co.com", "555-0142", "7946", "555.123.4567"} {
		if strings.Contains(got, leaked) {
			t.Errorf("%q is still in %q", leaked, got)
		}
	}
	for _, kept := range []string{"Founded 2015", "$1,200"} {
		if !strings.Contains(got, kept) {
			t.Errorf("%q was removed from %q", kept, got)
		}
	}
}
