package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/3thanHead/consultancy/services/lead/internal/lead"
)

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func TestCreateGetAndList(t *testing.T) {
	var logs bytes.Buffer
	h := NewRouter(lead.NewMemoryStore(), slog.New(slog.NewTextHandler(&logs, nil)))

	if rec := do(h, "GET", "/v1/leads", ""); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"leads":[]}` {
		t.Errorf("empty list = %d %s", rec.Code, rec.Body)
	}

	rec := do(h, "POST", "/v1/leads", `{"source":"contact_us","company":{"name":"Acme","domain":"acme.example"},
		"contact":{"name":"Ana","email":"ana@acme.example"},"notes":"Hello"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	var l lead.Lead
	if err := json.Unmarshal(rec.Body.Bytes(), &l); err != nil {
		t.Fatal(err)
	}
	if l.Source != lead.SourceContactUs || l.Stage != "new" || l.Contact.Email != "ana@acme.example" {
		t.Errorf("created %+v", l)
	}
	if strings.Contains(logs.String(), "Ana") || strings.Contains(logs.String(), "acme") || !strings.Contains(logs.String(), l.ID) {
		t.Errorf("the log must name the lead by ID only: %s", &logs)
	}

	got := do(h, "GET", rec.Header().Get("Location"), "")
	if got.Code != 200 || got.Body.String() != rec.Body.String() {
		t.Errorf("get = %d %s, want %s", got.Code, got.Body, rec.Body)
	}
	if list := do(h, "GET", "/v1/leads?limit=1", ""); list.Code != 200 || !strings.Contains(list.Body.String(), l.ID) {
		t.Errorf("list = %d %s", list.Code, list.Body)
	}
}

func TestBadRequests(t *testing.T) {
	h := NewRouter(lead.NewMemoryStore(), slog.New(slog.DiscardHandler))
	valid := `{"source":"manual","contact":{"name":"Ana"}}`
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"POST", "/v1/leads", "", 400},
		{"POST", "/v1/leads", "{}", 400},
		{"POST", "/v1/leads", `{"source":"billboard","contact":{"name":"Ana"}}`, 400},
		{"POST", "/v1/leads", `{"source":"manual","stage":"won","contact":{"name":"Ana"}}`, 400},
		{"POST", "/v1/leads", valid + valid, 400},
		{"POST", "/v1/leads", valid + "}", 400},
		{"POST", "/v1/leads", `{"notes":"` + strings.Repeat("a", maxBody) + `"}`, 400},
		{"GET", "/v1/leads?limit=0", "", 400},
		{"GET", "/v1/leads?limit=201", "", 400},
		{"GET", "/v1/leads?limit=all", "", 400},
		{"GET", "/v1/leads/nope", "", 404},
		{"DELETE", "/v1/leads", "", 405},
	} {
		if rec := do(h, tc.method, tc.path, tc.body); rec.Code != tc.status {
			t.Errorf("%s %s %.60s = %d %s, want %d", tc.method, tc.path, tc.body, rec.Code, rec.Body, tc.status)
		}
	}
}

type brokenStore struct{}

var errBroken = errors.New("password=hunter2")

func (brokenStore) Create(context.Context, lead.New) (lead.Lead, error) {
	return lead.Lead{}, errBroken
}
func (brokenStore) Get(context.Context, string) (lead.Lead, error) { return lead.Lead{}, errBroken }
func (brokenStore) List(context.Context, int) ([]lead.Lead, error) { return nil, errBroken }

func TestStoreErrorsAreNotShown(t *testing.T) {
	h := NewRouter(brokenStore{}, slog.New(slog.DiscardHandler))
	for _, rec := range []*httptest.ResponseRecorder{
		do(h, "POST", "/v1/leads", `{"source":"manual","contact":{"name":"Ana"}}`),
		do(h, "GET", "/v1/leads", ""),
		do(h, "GET", "/v1/leads/x", ""),
	} {
		if rec.Code != 500 || strings.Contains(rec.Body.String(), "hunter2") {
			t.Errorf("response = %d %s", rec.Code, rec.Body)
		}
	}
}
