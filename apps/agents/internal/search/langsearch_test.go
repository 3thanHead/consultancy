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

	"github.com/3thanHead/consultancy/packages/go/config"
)

// fakeLangSearch plays LangSearch's web search endpoint.
type fakeLangSearch struct {
	mu     sync.Mutex
	status int // HTTP status; 0 is 200
	reply  map[string]any
	auth   string
	body   map[string]any
}

func (f *fakeLangSearch) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.auth = r.Header.Get("Authorization")
	_ = json.NewDecoder(r.Body).Decode(&f.body)
	if f.status != 0 {
		w.WriteHeader(f.status)
	}
	_ = json.NewEncoder(w).Encode(f.reply)
}

// pages is a LangSearch reply with these results, each {name, url, snippet}.
func pages(results ...[3]string) map[string]any {
	var value []map[string]any
	for _, r := range results {
		value = append(value, map[string]any{"name": r[0], "url": r[1], "snippet": r[2]})
	}
	return map[string]any{"code": 200, "data": map[string]any{"webPages": map[string]any{"value": value}}, "usage": map[string]any{"input_tokens": 5, "output_tokens": 900}}
}

func newTestLangSearch(t *testing.T, f *fakeLangSearch) *LangSearch {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	s, err := NewLangSearch(LangSearchConfig{URL: srv.URL, APIKey: config.NewSecret("test-key")})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// dentists is shaped like LangSearch's answer to "dentists in Columbus OH"
// on 2026-12-21: mostly directories and lists, a few practices' own sites.
var dentists = pages(
	[3]string{"Dentists in Columbus, OH - Local Business Directory", "https://www.promptloop.com/directory/columbus-dental",
		"Dentists in Columbus, OH\n\nGrandview Dental Care\n\nPhone: (614) 486-7378\n\nWebsite: https://www.grandviewdentalcare.com/\n\nMerion Village Dental\n\nWebsite: https://www.merionvillagedental.com/our-location/"},
	[3]string{"Dentists - Columbus, OH", "https://docspot.com/d/oh/columbus/dentists", "We found over 500 dentists near Columbus, OH."},
	[3]string{"Best Dentists in Columbus, OH", "https://doctor.webmd.com/providers/dentist/ohio/columbus", "Find the best dentists."},
	[3]string{"Top 10 Dentists In Columbus", "https://nigerianhomepage.net/top-10-dentists", "Our pick of the best."},
	[3]string{"ID Plumbers", "https://garagealnour.com/plumbers", "Plumber Directory ID Plumbers Browse plumbers in ID"},
	[3]string{"Dental practices in Columbus, OH", "https://hydcodorde.web.app/dental", "Spam."},
	[3]string{"Dental Office Columbus, OH | Smiles Ahead Family Dentistry", "https://smilesaheadfamilydentistry.com/",
		"When choosing a dentist, there are many options. Call us at (614) 555-0142 or write to frontdesk@smilesahead.example."},
	[3]string{"Family Dentist Columbus, OH | Smiles Ahead Family Dentistry", "https://smilesaheadfamilydentistry.com/family", "The same practice again."},
	[3]string{"Accountants in Bristol | RR Accountants", "https://rraccountants.uk/", "Accountants in Bristol for limited companies."},
	[3]string{"Merion Village Dental", "https://www.merionvillagedental.com/", "Dentistry in German Village."},
)

func TestLangSearchGivesCompaniesOwnSites(t *testing.T) {
	f := &fakeLangSearch{reply: dentists}
	res, err := newTestLangSearch(t, f).Search(context.Background(), "dentists in Columbus OH")
	if err != nil {
		t.Fatal(err)
	}
	if f.auth != "Bearer test-key" {
		t.Errorf("Authorization = %q", f.auth)
	}
	if f.body["query"] != "dentists in Columbus OH" || f.body["count"] != float64(10) {
		t.Errorf("request = %v", f.body)
	}

	var got []string
	for _, s := range res.Sources {
		got = append(got, s.URL)
	}
	// Own sites first, each domain once, then the websites a listing named,
	// at their homepage; directories, lists and free hosts left out.
	want := []string{
		"https://smilesaheadfamilydentistry.com/",
		"https://rraccountants.uk/",
		"https://www.merionvillagedental.com/",
		"https://www.grandviewdentalcare.com/",
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("sources:\n got %v\nwant %v", got, want)
	}
	for _, s := range []string{"promptloop", "docspot", "webmd", "nigerianhomepage", "garagealnour", "web.app"} {
		if strings.Contains(res.Answer, s+".") && !strings.Contains(res.Answer, "listed on "+s) {
			t.Errorf("the answer offers the listing %s:\n%s", s, res.Answer)
		}
	}
	for _, s := range []string{"6 directories and lists left out", "grandviewdentalcare.com (listed on promptloop.com)", "Smiles Ahead Family Dentistry, smilesaheadfamilydentistry.com: When choosing"} {
		if !strings.Contains(res.Answer, s) {
			t.Errorf("the answer doesn't say %q:\n%s", s, res.Answer)
		}
	}
	for _, s := range []string{"555-0142", "frontdesk@", "486-7378"} {
		if strings.Contains(res.Answer, s) {
			t.Errorf("the answer keeps the contact detail %q:\n%s", s, res.Answer)
		}
	}
}

func TestLangSearchWithOnlyListings(t *testing.T) {
	f := &fakeLangSearch{reply: pages([3]string{"Dentists - Columbus, OH", "https://docspot.com/d", "Over 500 dentists."})}
	res, err := newTestLangSearch(t, f).Search(context.Background(), "dentists in Columbus OH")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Sources) != 0 || !strings.Contains(res.Answer, "only 1 directories and lists") || !strings.Contains(res.Answer, "Try other words") {
		t.Errorf("result = %+v", res)
	}
}

func TestLangSearchErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		reply  map[string]any
		want   error
	}{
		{"used up", http.StatusTooManyRequests, map[string]any{"code": 429, "msg": "daily token allowance exceeded"}, errLangSearchUsedUp},
		{"used up in the body", 0, map[string]any{"code": 429, "msg": "daily token allowance exceeded"}, errLangSearchUsedUp},
		{"key refused", http.StatusUnauthorized, map[string]any{"code": 401}, errLangSearchDown},
		{"server error", http.StatusInternalServerError, nil, errLangSearchDown},
		{"error in the body", 0, map[string]any{"code": 500, "msg": "internal"}, errLangSearchDown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newTestLangSearch(t, &fakeLangSearch{status: tc.status, reply: tc.reply}).Search(context.Background(), "dentists in Columbus OH")
			if !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
			if err != nil && strings.Contains(err.Error(), "test-key") {
				t.Errorf("the error shows the key: %v", err)
			}
		})
	}
}

func TestLangSearchNeedsAKey(t *testing.T) {
	if _, err := NewLangSearch(LangSearchConfig{}); err == nil {
		t.Error("NewLangSearch without a key: want an error")
	}
}

func TestIsDirectory(t *testing.T) {
	for domain, want := range map[string]bool{
		"yelp.com":                       true,
		"doctor.webmd.com":               true,
		"dentists.nhere.me":              true,
		"freeindex.co.uk":                true,
		"smilesaheadfamilydentistry.com": false,
		"pkf-francisclark.co.uk":         false,
		"bbb.org.example.com":            false,
		"reviews.yelp.de.example.com":    false,
	} {
		if got := IsDirectory(domain); got != want {
			t.Errorf("IsDirectory(%q) = %v, want %v", domain, got, want)
		}
	}
}

func TestIsListing(t *testing.T) {
	for title, want := range map[string]bool{
		"Dentists in Columbus, OH":                     true,
		"Dentists In Columbus, OH":                     true,
		"Machine Shops in Dayton, Ohio":                true,
		"Top 10 Dentists In Columbus":                  true,
		"Find Accountants Near You":                    true,
		"8 BEST Accountants In Bristol September 2026": true,
		"Accountants in Bristol | RR Accountants":      false,
		"Dentist – Columbus, OH":                       false,
		"Boise Plumbing Services":                      false,
		"Sears Plumbing | Plumbers in Boise, ID":       false,
	} {
		if got := isListing(hit{title: title}, 0); got != want {
			t.Errorf("isListing(%q) = %v, want %v", title, got, want)
		}
	}
}

func TestRegistered(t *testing.T) {
	for domain, want := range map[string]string{
		"doctor.webmd.com":      "webmd.com",
		"shop.example.co.uk":    "example.co.uk",
		"freeindex.co.uk":       "freeindex.co.uk",
		"www.abc.de":            "abc.de",
		"clinic.example.com.au": "example.com.au",
		"localhost":             "localhost",
	} {
		if got := registered(domain); got != want {
			t.Errorf("registered(%q) = %q, want %q", domain, got, want)
		}
	}
}
