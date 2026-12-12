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
func (brokenStore) Get(context.Context, string) (lead.Lead, error)         { return lead.Lead{}, errBroken }
func (brokenStore) List(context.Context, lead.Filter) ([]lead.Lead, error) { return nil, errBroken }

func (brokenStore) Move(context.Context, string, lead.Move) (lead.Lead, error) {
	return lead.Lead{}, errBroken
}
func (brokenStore) History(context.Context, string) ([]lead.Change, error) {
	return nil, errBroken
}

func (brokenStore) Owners(context.Context) ([]string, error) { return nil, errBroken }
func (brokenStore) Assign(context.Context, string, lead.Assignment) (lead.Lead, error) {
	return lead.Lead{}, errBroken
}

func TestAssignAndFilter(t *testing.T) {
	h := NewRouter(lead.NewMemoryStore(), slog.New(slog.DiscardHandler))
	var l lead.Lead
	if err := json.Unmarshal(do(h, "POST", "/v1/leads", `{"source":"manual","contact":{"name":"Ana"}}`).Body.Bytes(), &l); err != nil {
		t.Fatal(err)
	}
	path := "/v1/leads/" + l.ID
	for _, body := range []string{"{}", `{"owner":"ana"}`, `{"owner":"a@example.com","actor":"me"}`} {
		if rec := do(h, "POST", path+"/owner", body); rec.Code != 400 {
			t.Errorf("assign %s = %d %s, want 400", body, rec.Code, rec.Body)
		}
	}
	req := httptest.NewRequest("POST", path+"/owner", strings.NewReader(`{"owner":"Kim@example.com"}`))
	req.Header.Set(staffHeader, "boss@example.com")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"owner":"kim@example.com"`) || !strings.Contains(rec.Body.String(), `"next_stages":["contacted"`) {
		t.Errorf("assign = %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", path+"/history", ""); !strings.Contains(rec.Body.String(), `"field":"owner","from":"","to":"kim@example.com","reason":"","actor":"boss@example.com"`) {
		t.Errorf("history = %s", rec.Body)
	}
	if rec := do(h, "GET", "/v1/leads/owners", ""); strings.TrimSpace(rec.Body.String()) != `{"owners":["kim@example.com"]}` {
		t.Errorf("owners = %s", rec.Body)
	}
	for query, want := range map[string]bool{
		"owner=kim@example.com": true, "owner=none": false, "owner=boss@example.com": false,
		"source=manual&stage=new&q=ANA": true, "source=contact_us": false, "stage=won": false, "q=bob": false,
	} {
		if rec := do(h, "GET", "/v1/leads?"+query, ""); rec.Code != 200 || strings.Contains(rec.Body.String(), l.ID) != want {
			t.Errorf("%s = %d %s, want the lead: %v", query, rec.Code, rec.Body, want)
		}
	}
	for _, query := range []string{"source=billboard", "stage=lunch", "q=" + strings.Repeat("a", 201), "q=%00"} {
		if rec := do(h, "GET", "/v1/leads?"+query, ""); rec.Code != 400 {
			t.Errorf("%.30s = %d, want 400", query, rec.Code)
		}
	}
}

func TestMoveAndHistory(t *testing.T) {
	h := NewRouter(lead.NewMemoryStore(), slog.New(slog.DiscardHandler))
	var l lead.Lead
	if err := json.Unmarshal(do(h, "POST", "/v1/leads", `{"source":"manual","contact":{"name":"Ana"}}`).Body.Bytes(), &l); err != nil {
		t.Fatal(err)
	}
	path := "/v1/leads/" + l.ID
	if rec := do(h, "GET", path+"/history", ""); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"changes":[]}` {
		t.Errorf("new lead's history = %d %s", rec.Code, rec.Body)
	}
	for _, tc := range []struct {
		path, body string
		status     int
		want       string
	}{
		{path, `{"stage":"contacted"}`, 200, `"stage":"contacted"`},
		{path, `{"stage":"won"}`, 409, "from contacted it can move to"},
		{path, `{"stage":"lunch"}`, 400, "isn't one a lead can have"},
		{path, `{"stage":"declined","reason":" "}`, 400, "a reason is required"},
		{path, `{"stage":"declined","actor":"me"}`, 400, "body must be"},
		{path, `{"stage":"declined","reason":"Too expensive"}`, 200, `"stage":"declined"`},
		{"/v1/leads/nope", `{"stage":"contacted"}`, 404, "no such lead"},
	} {
		if rec := do(h, "POST", tc.path+"/stage", tc.body); rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s = %d %s, want %d %q", tc.body, rec.Code, rec.Body, tc.status, tc.want)
		}
	}
	rec := do(h, "GET", path+"/history", "")
	if !strings.Contains(rec.Body.String(), `"field":"stage","from":"contacted","to":"declined","reason":"Too expensive","actor":"unauthenticated"`) {
		t.Errorf("history = %s", rec.Body)
	}
	if rec := do(h, "GET", "/v1/leads/nope/history", ""); rec.Code != 404 {
		t.Errorf("unknown lead's history = %d", rec.Code)
	}
}

func TestStoreErrorsAreNotShown(t *testing.T) {
	h := NewRouter(brokenStore{}, slog.New(slog.DiscardHandler))
	for _, rec := range []*httptest.ResponseRecorder{
		do(h, "POST", "/v1/leads", `{"source":"manual","contact":{"name":"Ana"}}`),
		do(h, "GET", "/v1/leads", ""),
		do(h, "GET", "/v1/leads/x", ""),
		do(h, "POST", "/v1/leads/x/stage", `{"stage":"won"}`),
		do(h, "GET", "/v1/leads/x/history", ""),
		do(h, "POST", "/v1/leads/x/owner", `{"owner":""}`),
		do(h, "GET", "/v1/leads/owners", ""),
	} {
		if rec.Code != 500 || strings.Contains(rec.Body.String(), "hunter2") {
			t.Errorf("response = %d %s", rec.Code, rec.Body)
		}
	}
}
