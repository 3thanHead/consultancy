package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProxiesToUpstream(t *testing.T) {
	var gotPath string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	router, err := NewRouter(Upstreams{Leads: upstream.URL, Scheduling: upstream.URL, Contracts: upstream.URL})
	if err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/leads", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if gotPath != "/v1/leads" {
		t.Errorf("upstream path = %q, want /v1/leads", gotPath)
	}
}

func TestInvalidUpstream(t *testing.T) {
	if _, err := NewRouter(Upstreams{Leads: "not a url"}); err == nil {
		t.Fatal("expected error for invalid upstream URL")
	}
}
