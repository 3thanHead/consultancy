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

	"github.com/3thanHead/consultancy/apps/intake/internal/intake"
)

type fakeLeads struct {
	made []intake.Lead
	err  error
}

func (f *fakeLeads) Create(_ context.Context, l intake.Lead) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.made = append(f.made, l)
	return "0f8fad5b-d9cb-469f-a165-70867728950e", nil
}

func post(h http.Handler, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/intake", strings.NewReader(body)))
	return rec
}

const valid = `{"name":"Ana Silva","email":"Ana@Acme.Example","company":"Acme",
	"website":"https://www.acme.example","phone":"555 0100","workflow":"Vendor forms by hand","nickname":""}`

func TestIntakeMakesALead(t *testing.T) {
	var logs bytes.Buffer
	leads := &fakeLeads{}
	h := NewRouter(leads, slog.New(slog.NewTextHandler(&logs, nil)))

	rec := post(h, valid)
	if rec.Code != http.StatusAccepted || strings.TrimSpace(rec.Body.String()) != `{"status":"received"}` {
		t.Fatalf("intake = %d %s", rec.Code, rec.Body)
	}
	want := intake.Lead{
		Source:  "contact_us",
		Company: intake.Company{Name: "Acme", Domain: "acme.example"},
		Contact: intake.Contact{Name: "Ana Silva", Email: "ana@acme.example", Phone: "555 0100"},
		Notes:   "Vendor forms by hand",
	}
	if len(leads.made) != 1 || leads.made[0] != want {
		t.Errorf("made %+v, want %+v", leads.made, want)
	}
	if strings.Contains(logs.String(), "Ana") || strings.Contains(logs.String(), "acme") ||
		!strings.Contains(logs.String(), "0f8fad5b") {
		t.Errorf("the log must name the lead by ID only: %s", &logs)
	}
}

func TestIntakeHoneypot(t *testing.T) {
	leads := &fakeLeads{}
	h := NewRouter(leads, slog.New(slog.DiscardHandler))
	rec := post(h, strings.Replace(valid, `"nickname":""`, `"nickname":"bot"`, 1))
	if rec.Code != http.StatusAccepted || strings.TrimSpace(rec.Body.String()) != `{"status":"received"}` {
		t.Errorf("caught intake = %d %s, want the same answer as a real one", rec.Code, rec.Body)
	}
	if len(leads.made) != 0 {
		t.Errorf("a caught intake made %d leads", len(leads.made))
	}
}

func TestIntakeFieldErrors(t *testing.T) {
	leads := &fakeLeads{}
	h := NewRouter(leads, slog.New(slog.DiscardHandler))
	rec := post(h, `{"name":"","email":"ana","company":"Acme","workflow":"x"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("intake = %d %s", rec.Code, rec.Body)
	}
	var got struct {
		Error  string            `json:"error"`
		Fields map[string]string `json:"fields"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Error == "" || got.Fields["name"] == "" || got.Fields["email"] == "" || len(got.Fields) != 2 {
		t.Errorf("errors = %+v", got)
	}
	if len(leads.made) != 0 {
		t.Errorf("an invalid intake made %d leads", len(leads.made))
	}
}

func TestIntakeBadBodies(t *testing.T) {
	h := NewRouter(&fakeLeads{}, slog.New(slog.DiscardHandler))
	for _, body := range []string{
		"", "[]", "not json",
		`{"name":"Ana","source":"manual"}`, // only the form's fields
		valid + valid,
		`{"workflow":"` + strings.Repeat("a", 70<<10) + `"}`,
	} {
		if rec := post(h, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%.40q = %d, want 400", body, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/intake", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /v1/intake = %d, want 405", rec.Code)
	}
}

func TestIntakeLeadServiceDown(t *testing.T) {
	var logs bytes.Buffer
	h := NewRouter(&fakeLeads{err: errors.New("the lead service answered 503")}, slog.New(slog.NewTextHandler(&logs, nil)))
	rec := post(h, valid)
	if rec.Code != http.StatusBadGateway {
		t.Errorf("intake with the lead service down = %d, want 502", rec.Code)
	}
	if !strings.Contains(logs.String(), "503") || strings.Contains(logs.String(), "Ana") {
		t.Errorf("log = %s", &logs)
	}
}
