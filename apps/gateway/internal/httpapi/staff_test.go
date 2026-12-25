package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func staffRouter(t *testing.T, mode string) (http.Handler, *[]*http.Request) {
	t.Helper()
	var got []*http.Request
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = append(got, r) }))
	t.Cleanup(upstream.Close)
	auth, err := NewStaffAuth(mode, "Ana@example.com", false)
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewRouter(Upstreams{Workflows: upstream.URL, Lead: upstream.URL, Agents: upstream.URL, Intake: upstream.URL}, nil, auth, Edge{})
	if err != nil {
		t.Fatal(err)
	}
	return h, &got
}

func send(h http.Handler, method, path string, header ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for i := 0; i < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestStaffReachLeadsAsThemselves(t *testing.T) {
	h, got := staffRouter(t, "local")
	if rec := send(h, "GET", "/api/v1/me"); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"email":"ana@example.com"}` {
		t.Errorf("me = %d %s", rec.Code, rec.Body)
	}
	if rec := send(h, "POST", "/api/v1/leads/x/owner", StaffHeader, "boss@example.com"); rec.Code != 200 {
		t.Fatalf("leads = %d %s", rec.Code, rec.Body)
	}
	r := (*got)[0]
	if v := r.Header.Values(StaffHeader); r.URL.Path != "/v1/leads/x/owner" || len(v) != 1 || v[0] != "ana@example.com" {
		t.Errorf("upstream got %s as %v, want the signed-in staff member only", r.URL.Path, v)
	}
}

func TestOthersCannotReachLeads(t *testing.T) {
	h, got := staffRouter(t, "off")
	for _, path := range []string{"/api/v1/me", "/api/v1/leads", "/api/v1/leads/x", "/api/v1/leads/x/history"} {
		if rec := send(h, "GET", path, StaffHeader, "boss@example.com"); rec.Code != 403 {
			t.Errorf("%s = %d, want 403", path, rec.Code)
		}
	}
	if len(*got) != 0 {
		t.Errorf("%d requests reached the lead service", len(*got))
	}
}

func TestPublicRoutesDropAForgedIdentity(t *testing.T) {
	h, got := staffRouter(t, "local")
	send(h, "GET", "/api/v1/workflows", StaffHeader, "boss@example.com")
	if v := (*got)[0].Header.Get(StaffHeader); v != "" {
		t.Errorf("workflows got %s: %s", StaffHeader, v)
	}
}

func TestOtherWebsitesCannotChangeLeads(t *testing.T) {
	h, got := staffRouter(t, "local")
	if rec := send(h, "POST", "/api/v1/leads", "Sec-Fetch-Site", "cross-site"); rec.Code != 403 || len(*got) != 0 {
		t.Errorf("cross-site change = %d, %d reached the service", rec.Code, len(*got))
	}
}

func TestNewStaffAuthRefuses(t *testing.T) {
	for _, tc := range []struct {
		mode, email string
		cloud       bool
	}{{"local", "ana@example.com", true}, {"local", "", false}, {"local", "ana", false}, {"iap", "ana@example.com", false}, {"", "", true}} {
		if _, err := NewStaffAuth(tc.mode, tc.email, tc.cloud); err == nil {
			t.Errorf("NewStaffAuth(%+v) succeeded", tc)
		}
	}
	if _, err := NewStaffAuth("off", "", true); err != nil {
		t.Errorf("off in the cloud: %v", err)
	}
}
