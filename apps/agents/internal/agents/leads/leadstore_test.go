package leads

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLeadService(t *testing.T) {
	var posted map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/leads":
			// The search matches text anywhere, so it returns near misses too.
			_, _ = w.Write([]byte(`{"leads":[{"company":{"domain":"notacme.com"}},{"contact":{"name":"x"}},{"company":{"domain":"ACME.com"}}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/leads":
			_ = json.NewDecoder(r.Body).Decode(&posted)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"lead-1"}`))
		default:
			http.Error(w, `{"error":"nope"}`, http.StatusTeapot)
		}
	}))
	defer srv.Close()
	s := NewLeadService(srv.URL + "/")

	if ok, err := s.Exists(context.Background(), "acme.com"); err != nil || !ok {
		t.Errorf("Exists(acme.com) = %v, %v; want true", ok, err)
	}
	if ok, err := s.Exists(context.Background(), "acme.co"); err != nil || ok {
		t.Errorf("Exists(acme.co) = %v, %v; want false (only exact domains match)", ok, err)
	}
	id, err := s.Add(context.Background(), NewLead{CompanyName: "Acme", Domain: "acme.com", Notes: "why"})
	if err != nil || id != "lead-1" {
		t.Fatalf("Add = %q, %v", id, err)
	}
	if posted["source"] != "research_agent" || posted["notes"] != "why" ||
		posted["company"].(map[string]any)["domain"] != "acme.com" {
		t.Errorf("posted %v", posted)
	}
}

func TestLeadServiceReportsErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"company.domain must be a domain"}`))
	}))
	defer srv.Close()
	_, err := NewLeadService(srv.URL).Add(context.Background(), NewLead{CompanyName: "x", Domain: "bad"})
	if err == nil || err.Error() != "lead service answered 400: company.domain must be a domain" {
		t.Errorf("got %v", err)
	}
}
