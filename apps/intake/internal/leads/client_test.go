package leads

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/3thanHead/consultancy/apps/intake/internal/intake"
)

var ana = intake.Lead{
	Source:  intake.SourceContactUs,
	Company: intake.Company{Name: "Acme"},
	Contact: intake.Contact{Name: "Ana", Email: "ana@acme.example"},
	Notes:   "Vendor forms",
}

func TestCreate(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/leads" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("request = %s %s %q", r.Method, r.URL.Path, r.Header.Get("Content-Type"))
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"0f8fad5b-d9cb-469f-a165-70867728950e","source":"contact_us"}`))
	}))
	defer srv.Close()

	c, err := New(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	id, err := c.Create(context.Background(), ana)
	if err != nil || id != "0f8fad5b-d9cb-469f-a165-70867728950e" {
		t.Fatalf("Create = %q, %v", id, err)
	}
	// The lead service's shape, with empty optional fields left out.
	want := map[string]any{
		"source":  "contact_us",
		"company": map[string]any{"name": "Acme"},
		"contact": map[string]any{"name": "Ana", "email": "ana@acme.example"},
		"notes":   "Vendor forms",
	}
	gotJSON, _ := json.Marshal(got)
	wantJSON, _ := json.Marshal(want)
	if string(gotJSON) != string(wantJSON) {
		t.Errorf("sent %s, want %s", gotJSON, wantJSON)
	}
}

func TestCreateFailures(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"refused": func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, `{"error":"contact.email must be an email address: ana@acme.example"}`, http.StatusBadRequest)
		},
		"down":  func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) },
		"no id": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusCreated) },
	} {
		srv := httptest.NewServer(handler)
		c, _ := New(srv.URL)
		_, err := c.Create(context.Background(), ana)
		srv.Close()
		if err == nil {
			t.Errorf("%s: no error", name)
		} else if strings.Contains(err.Error(), "ana@") {
			t.Errorf("%s: the error repeats the lead: %v", name, err)
		}
	}

	c, _ := New("http://127.0.0.1:1")
	if _, err := c.Create(context.Background(), ana); err == nil {
		t.Error("an unreachable lead service gave no error")
	}
}

func TestNewRejectsBadURLs(t *testing.T) {
	for _, u := range []string{"", "localhost:8082", "ftp://lead", "http://"} {
		if _, err := New(u); err == nil {
			t.Errorf("New(%q) took it", u)
		}
	}
}
