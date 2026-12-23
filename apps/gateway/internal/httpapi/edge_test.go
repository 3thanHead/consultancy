package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestParseRate(t *testing.T) {
	if r, err := ParseRate("5/10m"); err != nil || r != (Rate{N: 5, Per: 10 * time.Minute}) {
		t.Errorf("ParseRate(5/10m) = %+v, %v", r, err)
	}
	for _, bad := range []string{"", "5", "/10m", "0/10m", "-1/10m", "five/10m", "5/", "5/ten", "5/-1m", "5/0s"} {
		if _, err := ParseRate(bad); err == nil {
			t.Errorf("ParseRate(%q) took it", bad)
		}
	}
}

func TestDefaultIntakeRate(t *testing.T) {
	if r := DefaultIntakeRate(true); r != (Rate{N: 5, Per: 10 * time.Minute}) {
		t.Errorf("on Cloud Run = %+v, want 5 per 10m", r)
	}
	if r := DefaultIntakeRate(false); r.N <= 5 {
		t.Errorf("locally = %+v, want room for the e2e suite", r)
	}
}

func TestClientIP(t *testing.T) {
	req := func(remote string, xff ...string) *http.Request {
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr = remote
		for _, v := range xff {
			r.Header.Add("X-Forwarded-For", v)
		}
		return r
	}
	for _, tc := range []struct {
		name        string
		r           *http.Request
		behindProxy bool
		want        string
	}{
		{"peer", req("203.0.113.7:5555"), false, "203.0.113.7"},
		{"peer, forwarded header ignored", req("203.0.113.7:5555", "198.51.100.1"), false, "203.0.113.7"},
		{"IPv6 peer", req("[2001:db8::1]:5555"), false, "2001:db8::1"},
		{"no peer", req("garbage"), false, ""},
		{"proxy: last hop", req("169.254.1.1:1", "1.2.3.4, 198.51.100.9"), true, "198.51.100.9"},
		{"proxy: last of several headers", req("169.254.1.1:1", "1.2.3.4", "198.51.100.9"), true, "198.51.100.9"},
		{"proxy: spoofed first entries", req("169.254.1.1:1", "10.0.0.1, 10.0.0.2, 198.51.100.9 "), true, "198.51.100.9"},
		{"proxy: no header", req("169.254.1.1:1"), true, ""},
		{"proxy: junk", req("169.254.1.1:1", "not-an-ip"), true, ""},
	} {
		if got := clientIP(tc.r, tc.behindProxy); got != tc.want {
			t.Errorf("%s: clientIP = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestLimiter(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := newLimiter(Rate{N: 2, Per: time.Minute})
	l.now = func() time.Time { return now }

	for i := range 2 {
		if ok, _ := l.allow("a"); !ok {
			t.Fatalf("request %d refused", i+1)
		}
	}
	now = now.Add(20 * time.Second)
	if ok, wait := l.allow("a"); ok || wait != 40*time.Second {
		t.Errorf("third request = %v, wait %v; want refused, 40s", ok, wait)
	}
	if ok, _ := l.allow("b"); !ok {
		t.Error("another visitor was refused")
	}
	now = now.Add(40 * time.Second)
	if ok, _ := l.allow("a"); !ok {
		t.Error("refused after the window ended")
	}
}

func TestLimiterBoundsMemory(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := newLimiter(Rate{N: 1, Per: time.Minute})
	l.now = func() time.Time { return now }
	for i := range maxTracked {
		l.allow(strconv.Itoa(i))
	}
	if ok, _ := l.allow("new"); ok {
		t.Error("a new visitor got in while every tracked window was live")
	}
	now = now.Add(time.Minute)
	if ok, _ := l.allow("new"); !ok {
		t.Error("expired windows weren't dropped")
	}
	if len(l.seen) != 1 {
		t.Errorf("tracking %d visitors, want 1", len(l.seen))
	}
}

func TestIntakeRoute(t *testing.T) {
	var paths []string
	var staff []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		staff = append(staff, r.Header.Get(StaffHeader))
		w.WriteHeader(http.StatusAccepted)
	}))
	defer upstream.Close()
	// Every other service fails the test: the form goes to the intake service.
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("intake reached the wrong service: %s %s", r.Method, r.URL.Path)
	}))
	defer other.Close()

	// No one is staff, yet the intake form is open.
	router, err := NewRouter(Upstreams{Workflows: other.URL, Lead: other.URL, Agents: other.URL, Intake: upstream.URL}, nil, nobody,
		Edge{Intake: Rate{N: 2, Per: time.Hour}})
	if err != nil {
		t.Fatal(err)
	}
	send := func(method, remote string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://gateway.example/api/v1/intake", nil)
		req.RemoteAddr = remote
		req.Header.Set(StaffHeader, "mallory@example.com")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	for i := range 2 {
		if rec := send("POST", "203.0.113.7:1"); rec.Code != http.StatusAccepted {
			t.Fatalf("POST %d = %d, want 202 from the lead service", i+1, rec.Code)
		}
	}
	rec := send("POST", "203.0.113.7:2")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Errorf("third POST = %d, Retry-After %q; want 429 with Retry-After", rec.Code, rec.Header().Get("Retry-After"))
	}
	if rec := send("POST", "198.51.100.9:1"); rec.Code != http.StatusAccepted {
		t.Errorf("another visitor's POST = %d, want 202", rec.Code)
	}
	if rec := send("GET", "203.0.113.7:3"); rec.Code != http.StatusAccepted {
		t.Errorf("GET past the limit = %d, want it passed on (only POSTs count)", rec.Code)
	}

	if len(paths) != 4 || paths[0] != "POST /v1/intake" {
		t.Errorf("upstream saw %v, want 4 requests to /v1/intake", paths)
	}
	for _, s := range staff {
		if s != "" {
			t.Errorf("a client's %s reached the lead service: %q", StaffHeader, s)
		}
	}
}

func TestIntakeRefusesUnknownVisitors(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	}))
	defer upstream.Close()
	router, err := NewRouter(Upstreams{Workflows: upstream.URL, Lead: upstream.URL, Agents: upstream.URL, Intake: upstream.URL}, nil, nobody,
		Edge{BehindProxy: true})
	if err != nil {
		t.Fatal(err)
	}
	// Behind Cloud Run's front end, a request without X-Forwarded-For can't be
	// counted, so it isn't let through.
	req := httptest.NewRequest("POST", "http://gateway.example/api/v1/intake", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("POST with no visitor IP = %d, want 429", rec.Code)
	}
}
