package leads

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testAgent = "ConsultancyLeadsBot/0.1"

func testFetcher() *Fetcher {
	return NewFetcher(FetcherConfig{UserAgent: testAgent, Timeout: 2 * time.Second, AllowPrivate: true})
}

// site serves a homepage and the given robots.txt (status 0 means 404).
func site(t *testing.T, robotsStatus int, robots string, home http.HandlerFunc) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, _ *http.Request) {
		if robotsStatus == 0 {
			http.NotFound(w, nil)
			return
		}
		w.WriteHeader(robotsStatus)
		_, _ = w.Write([]byte(robots))
	})
	mux.HandleFunc("/", home)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func page(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.Error(w, "only the homepage", http.StatusTeapot)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(body))
	}
}

func TestHomepageReadsOnlyTheRootPageAndNamesItself(t *testing.T) {
	var gotAgent string
	srv := site(t, 0, "", func(w http.ResponseWriter, r *http.Request) {
		gotAgent = r.UserAgent()
		page("<title>Acme</title><p>Hello</p>")(w, r)
	})
	page, err := testFetcher().Homepage(context.Background(), srv.URL+"/about/team?x=1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(page.Text, "Hello") || page.Domain != "127.0.0.1" {
		t.Errorf("got %+v", page)
	}
	if gotAgent != testAgent {
		t.Errorf("User-Agent %q, want %q", gotAgent, testAgent)
	}
}

func TestHomepageObeysRobotsTxt(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		robots  string
		blocked bool
	}{
		{"no robots.txt", 0, "", false},
		{"allows all", 200, "User-agent: *\nDisallow:\n", false},
		{"disallows all", 200, "User-agent: *\nDisallow: /\n", true},
		{"disallows only us", 200, "User-agent: ConsultancyLeadsBot\nDisallow: /\n\nUser-agent: *\nDisallow:\n", true},
		{"server error", 503, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := site(t, tt.status, tt.robots, page("<p>Hi</p>"))
			_, err := testFetcher().Homepage(context.Background(), srv.URL)
			if blocked := errors.Is(err, ErrBlocked); blocked != tt.blocked {
				t.Errorf("blocked = %v (err %v), want %v", blocked, err, tt.blocked)
			}
		})
	}
}

func TestHomepageRefusesWhatIsntAReadableHomepage(t *testing.T) {
	notHTML := site(t, 0, "", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write([]byte("%PDF"))
	})
	missing := site(t, 0, "", http.NotFound)
	slow := site(t, 0, "", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(5 * time.Second):
		case <-r.Context().Done():
		}
	})
	loop := site(t, 0, "", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/", http.StatusFound)
	})
	for name, website := range map[string]string{
		"not HTML": notHTML.URL, "404": missing.URL, "too slow": slow.URL, "redirect loop": loop.URL,
		"not http": "ftp://example.com", "credentials": "https://user:pw@example.com",
	} {
		if _, err := testFetcher().Homepage(context.Background(), website); err == nil {
			t.Errorf("%s: got no error", name)
		}
	}
}

func TestDefaultFetcherRefusesPrivateAddresses(t *testing.T) {
	srv := site(t, 0, "", page("<p>internal</p>"))
	f := NewFetcher(FetcherConfig{UserAgent: testAgent, Timeout: 2 * time.Second})
	_, err := f.Homepage(context.Background(), srv.URL)
	if err == nil || !strings.Contains(err.Error(), "not a public address") {
		t.Errorf("loopback: got %v, want a refusal", err)
	}
	for _, addr := range []string{"169.254.169.254:80", "10.0.0.1:443", "192.168.1.10:80", "[::1]:80"} {
		if refusePrivate("tcp", addr, nil) == nil {
			t.Errorf("%s: not refused", addr)
		}
	}
	if err := refusePrivate("tcp", "8.8.8.8:443", nil); err != nil {
		t.Errorf("public address refused: %v", err)
	}
}

func TestHomepageURL(t *testing.T) {
	for in, want := range map[string]string{
		"acme.com":                    "https://acme.com/",
		"www.acme.com/about":          "https://www.acme.com/",
		"http://acme.com:8080/x?y=1":  "http://acme.com:8080/",
		"  https://Acme.com/#contact": "https://Acme.com/",
	} {
		u, err := homepageURL(in)
		if err != nil || u.String() != want {
			t.Errorf("%q: got %v, %v; want %s", in, u, err, want)
		}
	}
}

func TestReadReadsAnyPageAndChecksRobotsForIt(t *testing.T) {
	srv := site(t, http.StatusOK, "User-agent: *\nDisallow: /private\n", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<p>page " + r.URL.Path + "</p>"))
	})
	p, err := testFetcher().Read(context.Background(), srv.URL+"/about#team")
	if err != nil {
		t.Fatal(err)
	}
	if p.Text != "page /about" || !strings.HasSuffix(p.URL, "/about") {
		t.Errorf("page = %+v", p)
	}
	if _, err := testFetcher().Read(context.Background(), srv.URL+"/private/x"); !errors.Is(err, ErrBlocked) {
		t.Errorf("err = %v, want ErrBlocked", err)
	}
}

func TestPageURL(t *testing.T) {
	for in, want := range map[string]string{
		"acme.com":                    "https://acme.com/",
		"http://acme.com/about?x=1#y": "http://acme.com/about?x=1",
	} {
		u, err := pageURL(in)
		if err != nil || u.String() != want {
			t.Errorf("pageURL(%q) = %v, %v; want %s", in, u, err, want)
		}
	}
	for _, in := range []string{"", "ftp://acme.com", "https://u:p@acme.com"} {
		if _, err := pageURL(in); err == nil {
			t.Errorf("pageURL(%q) accepted", in)
		}
	}
}
