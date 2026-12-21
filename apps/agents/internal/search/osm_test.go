package search

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeOSM plays Nominatim (GET /search) and Overpass (POST /api/interpreter).
type fakeOSM struct {
	mu        sync.Mutex
	places    []map[string]any // Nominatim's answer
	elements  []map[string]any // Overpass's answer
	busy      int              // Overpass answers 429 this many times first
	searches  int              // Nominatim requests
	overpass  []string         // Overpass queries
	userAgent string
}

func (f *fakeOSM) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.userAgent = r.UserAgent()
	switch r.URL.Path {
	case "/search":
		f.searches++
		_ = json.NewEncoder(w).Encode(f.places)
	case "/api/interpreter":
		_ = r.ParseForm()
		f.overpass = append(f.overpass, r.PostForm.Get("data"))
		if f.busy > 0 {
			f.busy--
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte("<html>rate limited</html>"))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"elements": f.elements})
	default:
		http.NotFound(w, r)
	}
}

var bristol = []map[string]any{
	{"osm_type": "node", "osm_id": 1, "name": "Bristol", "boundingbox": []string{"51.45", "51.46", "-2.59", "-2.58"}},
	{"osm_type": "relation", "osm_id": 57539, "name": "City of Bristol", "boundingbox": []string{"51.3416261", "51.5444317", "-3.1178243", "-2.5104192"}},
}

func newTestOSM(t *testing.T, f *fakeOSM) *OSM {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return NewOSM(OSMConfig{
		NominatimURL: srv.URL,
		OverpassURLs: []string{srv.URL + "/api/interpreter"},
		UserAgent:    "TestBot/1",
		MinInterval:  time.Millisecond,
		RetryWait:    time.Millisecond,
	})
}

func TestOSMFindsBusinessesWithWebsites(t *testing.T) {
	f := &fakeOSM{places: bristol, elements: []map[string]any{
		{"tags": map[string]string{"name": "Digby Associates", "website": "https://www.digby-associates.co.uk/", "addr:city": "Bristol", "phone": "+44 117 000 0000", "email": "info@digby.test"}},
		{"tags": map[string]string{"name": "Adams Root", "contact:website": "adamsroot.co.uk"}},
		{"tags": map[string]string{"name": "PwC", "website": "https://www.pwc.co.uk"}},
		{"tags": map[string]string{"name": "PwC Temple Quay", "website": "https://pwc.co.uk/bristol"}}, // same domain: listed once
		{"tags": map[string]string{"name": "No Site Ltd", "website": "not a url"}},
	}}
	s := newTestOSM(t, f)
	res, err := s.Search(context.Background(), "Accountants in Bristol")
	if err != nil {
		t.Fatal(err)
	}
	q := f.overpass[0]
	for _, want := range []string{`nwr["office"="accountant"]["website"]["name"](51.341626,-3.117824,51.544432,-2.510419)`, `["contact:website"]`} {
		if !strings.Contains(q, want) {
			t.Errorf("Overpass query %q lacks %s", q, want)
		}
	}
	if len(res.Sources) != 3 {
		t.Fatalf("sources = %+v, want 3 (one per domain, only valid sites)", res.Sources)
	}
	if res.Sources[0].Title != "adamsroot.co.uk" || res.Sources[0].URL != "https://adamsroot.co.uk" {
		t.Errorf("first source = %+v, want adamsroot.co.uk with https added", res.Sources[0])
	}
	for _, want := range []string{"City of Bristol", "- Digby Associates, digby-associates.co.uk, Bristol", "OpenStreetMap contributors"} {
		if !strings.Contains(res.Answer, want) {
			t.Errorf("answer lacks %q:\n%s", want, res.Answer)
		}
	}
	for _, leak := range []string{"+44", "info@digby.test", "No Site"} {
		if strings.Contains(res.Answer, leak) {
			t.Errorf("answer has %q:\n%s", leak, res.Answer)
		}
	}
	if f.userAgent != "TestBot/1" {
		t.Errorf("User-Agent = %q", f.userAgent)
	}
}

func TestOSMMapsKindsToTags(t *testing.T) {
	for query, tag := range map[string]string{
		"plumbers near Austin, Texas":   `["craft"="plumber"]`,
		"recruitment agencies in Leeds": `["office"="employment_agency"]`,
		"law firms in Bristol":          `["office"="lawyer"]`,
		"dentist in Bristol":            `["amenity"="dentist"]`,
		"construction companies in X":   `["office"="construction_company"]`,
	} {
		f := &fakeOSM{places: bristol}
		if _, err := newTestOSM(t, f).Search(context.Background(), query); err != nil {
			t.Errorf("%q: %v", query, err)
			continue
		}
		if !strings.Contains(f.overpass[0], tag) {
			t.Errorf("%q: query %q lacks %s", query, f.overpass[0], tag)
		}
	}
}

func TestOSMErrorsTellTheModelWhatToDo(t *testing.T) {
	cases := map[string]struct {
		query  string
		places []map[string]any
		want   string
	}{
		"no place":        {"accountants", bristol, `like "accountants in Bristol"`},
		"unknown kind":    {"spreadsheet users in Bristol", bristol, "plumber"},
		"place not found": {"accountants in Nowhereville", nil, `no town or city called "Nowhereville"`},
		"no box":          {"accountants in Somewhere", []map[string]any{{"osm_type": "node", "osm_id": 5}}, "no town or city"},
		"too big":         {"accountants in Texas", []map[string]any{{"osm_type": "relation", "name": "Texas", "boundingbox": []string{"25.8", "36.5", "-106.6", "-93.5"}}}, "too big to search"},
	}
	for name, c := range cases {
		f := &fakeOSM{places: c.places}
		_, err := newTestOSM(t, f).Search(context.Background(), c.query)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to mention %q", name, err, c.want)
		}
		if len(f.overpass) != 0 {
			t.Errorf("%s: Overpass was called", name)
		}
	}
}

// A query OSM can't use wraps ErrQuery, so a harness doesn't count it, and
// suggests one built from its own words when it can.
func TestOSMSuggestsAQueryItCanUse(t *testing.T) {
	cases := map[string]string{
		"dentist office Columbus Ohio":    `try "dentists in Columbus Ohio"`,
		"senior dentist Columbus Ohio":    `try "dentists in Columbus Ohio"`,
		"senior dentists in Columbus, OH": `try "dentists in Columbus, OH"`,
		"law firm Boise":                  `try "law firms in Boise"`,
		"realtors near Austin":            "", // a known kind and a place: searched as it is
		"spreadsheet users in Bristol":    "doesn't know",
		"dentists":                        "like \"accountants in Bristol\"",
	}
	for query, want := range cases {
		f := &fakeOSM{places: bristol}
		_, err := newTestOSM(t, f).Search(context.Background(), query)
		if want == "" {
			if errors.Is(err, ErrQuery) {
				t.Errorf("%q: err = %v, want the query used", query, err)
			}
			continue
		}
		if !errors.Is(err, ErrQuery) || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want ErrQuery mentioning %q", query, err, want)
		}
		if strings.Contains(want, "try \"") != strings.Contains(err.Error(), "try \"") {
			t.Errorf("%q: err = %v, suggestion unexpected", query, err)
		}
	}
	if got := osmPlural("attorney"); got != "attorneys" {
		t.Errorf("osmPlural(attorney) = %q", got)
	}
	if got := osmPlural("hairdressers"); got != "hairdressers" {
		t.Errorf("osmPlural(hairdressers) = %q", got)
	}
}

func TestOSMRetriesWhenOverpassIsBusy(t *testing.T) {
	f := &fakeOSM{places: bristol, busy: 1, elements: []map[string]any{
		{"tags": map[string]string{"name": "Acme", "website": "acme.test"}},
	}}
	res, err := newTestOSM(t, f).Search(context.Background(), "accountants in Bristol")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.overpass) != 2 || len(res.Sources) != 1 {
		t.Errorf("attempts = %d, sources = %d; want 2 and 1", len(f.overpass), len(res.Sources))
	}

	f = &fakeOSM{places: bristol, busy: 10}
	if _, err := newTestOSM(t, f).Search(context.Background(), "accountants in Bristol"); err != errOSMBusy {
		t.Errorf("err = %v, want errOSMBusy after trying twice", err)
	}
	if len(f.overpass) != 2 {
		t.Errorf("attempts = %d, want 2", len(f.overpass))
	}
}

func TestOSMFallsBackToTheNextOverpassServer(t *testing.T) {
	// The first server is down for good, like a broken mirror that answers 200 with HTML.
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>runtime error</html>"))
	}))
	t.Cleanup(broken.Close)
	f := &fakeOSM{places: bristol, elements: []map[string]any{
		{"tags": map[string]string{"name": "Acme", "website": "acme.test"}},
	}}
	s := newTestOSM(t, f)
	s.cfg.OverpassURLs = append([]string{broken.URL}, s.cfg.OverpassURLs...)
	res, err := s.Search(context.Background(), "accountants in Bristol")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.overpass) != 1 || len(res.Sources) != 1 {
		t.Errorf("second server queries = %d, sources = %d; want 1 and 1", len(f.overpass), len(res.Sources))
	}
}

func TestOSMStopsOnABadQuery(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	t.Cleanup(bad.Close)
	f := &fakeOSM{places: bristol}
	s := newTestOSM(t, f)
	s.cfg.OverpassURLs = append([]string{bad.URL}, s.cfg.OverpassURLs...)
	if _, err := s.Search(context.Background(), "accountants in Bristol"); err == nil || err == errOSMBusy {
		t.Errorf("err = %v, want the refused-query error", err)
	}
	if len(f.overpass) != 0 {
		t.Error("tried another server after a 400")
	}
}

func TestOSMLooksUpEachPlaceOnceAndPacesNominatim(t *testing.T) {
	f := &fakeOSM{places: bristol}
	s := newTestOSM(t, f)
	s.cfg.MinInterval = 50 * time.Millisecond
	start := time.Now()
	for _, q := range []string{"accountants in Bristol", "lawyers in bristol", "dentists in Leeds"} {
		if _, err := s.Search(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	if f.searches != 2 {
		t.Errorf("Nominatim requests = %d, want 2 (Bristol cached)", f.searches)
	}
	if time.Since(start) < 50*time.Millisecond {
		t.Error("the second Nominatim request didn't wait MinInterval")
	}
}

func TestOSMSaysWhenNothingHasAWebsite(t *testing.T) {
	f := &fakeOSM{places: bristol, elements: []map[string]any{{"tags": map[string]string{"name": "Quiet Co"}}}}
	res, err := newTestOSM(t, f).Search(context.Background(), "plumbers in Bristol")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Sources) != 0 || !strings.Contains(res.Answer, "no plumbers with a website in City of Bristol") {
		t.Errorf("result = %+v", res)
	}
}

func TestOSMTreatsAnOverpassErrorRemarkAsBusy(t *testing.T) {
	// A query that timed out answers 200 with no elements and the error in "remark".
	timedOut := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"elements":[],"remark":"runtime error: Query timed out in \"query\" at line 1 after 26 seconds."}`))
	}))
	t.Cleanup(timedOut.Close)
	f := &fakeOSM{places: bristol, elements: []map[string]any{
		{"tags": map[string]string{"name": "Acme", "website": "acme.test"}},
	}}
	s := newTestOSM(t, f)
	s.cfg.OverpassURLs = append([]string{timedOut.URL}, s.cfg.OverpassURLs...)
	res, err := s.Search(context.Background(), "accountants in Bristol")
	if err != nil || len(res.Sources) != 1 {
		t.Errorf("err = %v, sources = %d; want the next server's answer", err, len(res.Sources))
	}
}

func TestOSMGivesUpAfterMaxWait(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	t.Cleanup(slow.Close)
	s := newTestOSM(t, &fakeOSM{places: bristol})
	s.cfg.OverpassURLs = []string{slow.URL}
	s.cfg.MaxWait = 100 * time.Millisecond
	start := time.Now()
	if _, err := s.Search(context.Background(), "accountants in Bristol"); err != errOSMBusy {
		t.Errorf("err = %v, want errOSMBusy", err)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("took %s, want about MaxWait", d)
	}
}

func TestOSMPadsATownMappedAsAPoint(t *testing.T) {
	f := &fakeOSM{places: []map[string]any{{"osm_type": "node", "name": "Tinyville", "boundingbox": []string{"50.0", "50.0", "-1.0", "-1.0"}}}}
	if _, err := newTestOSM(t, f).Search(context.Background(), "plumbers in Tinyville"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.overpass[0], "(49.950000,-1.050000,50.050000,-0.950000)") {
		t.Errorf("query %q, want a box 0.1° across around the point", f.overpass[0])
	}
}

func TestNewOSMCleansTheOverpassList(t *testing.T) {
	s := NewOSM(OSMConfig{OverpassURLs: []string{" https://a.test ", "", "https://b.test", " "}})
	if got := strings.Join(s.cfg.OverpassURLs, "|"); got != "https://a.test|https://b.test" {
		t.Errorf("servers = %q", got)
	}
	if s = NewOSM(OSMConfig{OverpassURLs: []string{"", " "}}); len(s.cfg.OverpassURLs) != len(DefaultOverpassURLs) {
		t.Errorf("servers = %q, want the defaults", s.cfg.OverpassURLs)
	}
}
