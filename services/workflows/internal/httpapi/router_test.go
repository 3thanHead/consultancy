package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/3thanHead/consultancy/pkg/config"
	"github.com/3thanHead/consultancy/services/workflows/internal/adapter"
	"github.com/3thanHead/consultancy/services/workflows/internal/adapter/database"
	"github.com/3thanHead/consultancy/services/workflows/internal/adapter/kv"
	"github.com/3thanHead/consultancy/services/workflows/internal/adapter/text"
	"github.com/3thanHead/consultancy/services/workflows/internal/workflow"
	"github.com/3thanHead/consultancy/services/workflows/scripts"
	"github.com/3thanHead/consultancy/services/workflows/templates"
)

func newRouter(t *testing.T) http.Handler {
	t.Helper()
	reg, err := adapter.NewRegistry(text.Adapter(), kv.Adapter(kv.NewMemory()), database.Adapter(config.Secret{}), scripts.Adapter())
	if err != nil {
		t.Fatal(err)
	}
	defs, err := workflow.Load(templates.FS, reg)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewRouter(workflow.NewEngine(defs, reg, workflow.NewMemoryStore(), log), log)
}

func do(t *testing.T, h http.Handler, method, path, body string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s %s: body isn't JSON: %s", method, path, rec.Body)
	}
	return rec.Code, out
}

func TestListAndGet(t *testing.T) {
	h := newRouter(t)
	code, body := do(t, h, "GET", "/v1/workflows", "")
	list, _ := body["workflows"].([]any)
	names := map[string]bool{}
	for _, w := range list {
		names[w.(map[string]any)["name"].(string)] = true
		if _, hasSteps := w.(map[string]any)["steps"]; hasSteps {
			t.Error("the list shows steps; it should show only inputs and outputs")
		}
	}
	if code != 200 || len(list) != len(names) || !names["client-intake"] || !names["database-check"] || !names["service-check"] {
		t.Errorf("list: %d %v", code, body)
	}

	code, body = do(t, h, "GET", "/v1/workflows/client-intake", "")
	if code != 200 || len(body["steps"].([]any)) != 3 {
		t.Errorf("get: %d %v", code, body)
	}
	if code, _ := do(t, h, "GET", "/v1/workflows/nope", ""); code != 404 {
		t.Errorf("unknown workflow: %d", code)
	}
}

func TestStartAndReadRun(t *testing.T) {
	h := newRouter(t)
	code, run := do(t, h, "POST", "/v1/workflows/client-intake/runs",
		`{"inputs": {"name": "Ada", "email": "ada@example.com", "company": "Acme Corp"}}`)
	if code != 201 || run["status"] != "succeeded" {
		t.Fatalf("start: %d %v", code, run)
	}
	if got := run["outputs"].(map[string]any)["intake_key"]; got != "intake/acme-corp/ada@example.com" {
		t.Errorf("intake_key = %v", got)
	}

	code, got := do(t, h, "GET", "/v1/workflows/runs/"+run["id"].(string), "")
	if code != 200 || got["status"] != "succeeded" || len(got["history"].([]any)) != 9 {
		t.Errorf("read run: %d %v", code, got)
	}
	if code, _ := do(t, h, "GET", "/v1/workflows/runs/missing", ""); code != 404 {
		t.Errorf("unknown run: %d", code)
	}
}

func TestFailedRunIsStillCreated(t *testing.T) {
	code, run := do(t, newRouter(t), "POST", "/v1/workflows/client-intake/runs",
		`{"inputs": {"name": "Ada", "email": "nope"}}`)
	if code != 201 || run["status"] != "failed" {
		t.Errorf("start: %d %v", code, run)
	}
}

func TestStartRejects(t *testing.T) {
	h := newRouter(t)
	for name, c := range map[string]struct {
		path, body string
		code       int
	}{
		"unknown workflow": {"/v1/workflows/nope/runs", `{"inputs": {}}`, 404},
		"not JSON":         {"/v1/workflows/client-intake/runs", `nope`, 400},
		"unknown field":    {"/v1/workflows/client-intake/runs", `{"inputs": {}, "x": 1}`, 400},
		"trailing data":    {"/v1/workflows/client-intake/runs", `{"inputs": {"name": "Ada", "email": "a@b.co"}} {}`, 400},
		"non-string input": {"/v1/workflows/client-intake/runs", `{"inputs": {"name": 1}}`, 400},
		"missing input":    {"/v1/workflows/client-intake/runs", `{"inputs": {"name": "Ada"}}`, 400},
		"unknown input":    {"/v1/workflows/client-intake/runs", `{"inputs": {"name": "Ada", "email": "a@b.co", "x": "y"}}`, 400},
	} {
		if code, body := do(t, h, "POST", c.path, c.body); code != c.code || body["error"] == "" {
			t.Errorf("%s: %d %v, want %d with an error", name, code, body, c.code)
		}
	}
}
