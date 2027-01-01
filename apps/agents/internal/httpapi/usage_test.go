package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/3thanHead/consultancy/apps/agents/internal/agents/hello"
	"github.com/3thanHead/consultancy/apps/agents/internal/llm"
	"github.com/3thanHead/consultancy/apps/agents/internal/registry"
	"github.com/3thanHead/consultancy/apps/agents/internal/usage"
)

// spy is a memory store that keeps the steps it was given.
type spy struct {
	*usage.MemoryStore
	mu    sync.Mutex
	steps []usage.Step
}

func (s *spy) Add(ctx context.Context, step usage.Step) (usage.Session, error) {
	s.mu.Lock()
	s.steps = append(s.steps, step)
	s.mu.Unlock()
	return s.MemoryStore.Add(ctx, step)
}

// countedServer runs hello on the fake model, counted as the service
// counts it.
func countedServer(t *testing.T) (string, *spy) {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h, err := hello.New(usage.Count(llm.Fake{}, "fake"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := registry.New(log, h)
	if err != nil {
		t.Fatal(err)
	}
	store := &spy{MemoryStore: usage.NewMemoryStore()}
	srv := httptest.NewServer(NewRouter(r, store, newFiles(t), log))
	t.Cleanup(srv.Close)
	return srv.URL, store
}

func post(t *testing.T, url, staff string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(`{"message":"hi"}`))
	if staff != "" {
		req.Header.Set(staffHeader, staff)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

// usageEvents reads an events stream and returns its usage reports.
func usageEvents(t *testing.T, res *http.Response) (reports []usage.Report, types []string) {
	t.Helper()
	lines := bufio.NewScanner(res.Body)
	for lines.Scan() {
		var e struct {
			Type  string
			Usage *usage.Report
		}
		if err := json.Unmarshal(lines.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		types = append(types, e.Type)
		if e.Usage != nil {
			reports = append(reports, *e.Usage)
		}
	}
	return reports, types
}

func TestEventsStreamSendsUsageAfterEachModelCall(t *testing.T) {
	url, store := countedServer(t)
	res := post(t, url+"/v1/agents/hello/runs?stream=events&session=thread-0001", "ada@example.com")
	reports, types := usageEvents(t, res)

	if strings.Join(types, ",") != "usage,answer,output" {
		t.Errorf("events = %v, want usage after the model call, then the answer and output", types)
	}
	if len(reports) != 1 {
		t.Fatalf("got %d usage events, want 1", len(reports))
	}
	u := reports[0]
	if u.Session != "thread-0001" || u.Model != "fake" || u.Input == 0 || u.Output == 0 ||
		u.TotalTokens != u.Input+u.Output || u.ModelCalls != 1 {
		t.Errorf("usage = %+v, want the session's tokens from one call", u)
	}
	if len(u.Estimates) == 0 || u.Estimates[0].Model != "openai/gpt-6-luna" || u.Estimates[0].USD <= 0 {
		t.Errorf("estimates = %+v, want a cost on gpt-6-luna", u.Estimates)
	}
	if len(store.steps) != 1 || store.steps[0].Staff != "ada@example.com" || store.steps[0].Agent != "hello" {
		t.Errorf("saved steps = %+v, want one, for hello, by the staff member the gateway named", store.steps)
	}
}

func TestSessionAddsUpAcrossRuns(t *testing.T) {
	url, _ := countedServer(t)
	first, _ := usageEvents(t, post(t, url+"/v1/agents/hello/runs?stream=events&session=thread-0002", ""))
	second, _ := usageEvents(t, post(t, url+"/v1/agents/hello/runs?stream=events&session=thread-0002", ""))
	other, _ := usageEvents(t, post(t, url+"/v1/agents/hello/runs?stream=events&session=thread-0003", ""))
	if len(first) != 1 || len(second) != 1 || len(other) != 1 {
		t.Fatalf("usage events: %d, %d, %d; want one a run", len(first), len(second), len(other))
	}
	if second[0].ModelCalls != 2 || second[0].TotalTokens != 2*first[0].TotalTokens {
		t.Errorf("second run = %+v, want the session's two runs together", second[0])
	}
	if other[0].ModelCalls != 1 {
		t.Errorf("another session = %+v, want its own run only", other[0])
	}
}

func TestJSONRunHasUsage(t *testing.T) {
	url, _ := countedServer(t)
	res := post(t, url+"/v1/agents/hello/runs", "")
	var body runResponse
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Usage == nil || body.Usage.ModelCalls != 1 || !strings.HasPrefix(body.Usage.Session, "run-") {
		t.Errorf("usage = %+v, want one call in a session of its own", body.Usage)
	}
}

func TestTextStreamHasUsage(t *testing.T) {
	url, _ := countedServer(t)
	b, _ := io.ReadAll(post(t, url+"/v1/agents/hello/runs?stream=true", "").Body)
	if !strings.Contains(string(b), "[usage] ") || !strings.Contains(string(b), " on openai/gpt-6-luna\n") {
		t.Errorf("got:\n%s\nwant a [usage] line with the cost on gpt-6-luna", b)
	}
}

func TestBadSession(t *testing.T) {
	url, store := countedServer(t)
	for _, s := range []string{"short", "has%20space", strings.Repeat("a", 65)} {
		res := post(t, url+"/v1/agents/hello/runs?stream=events&session="+s, "")
		if res.StatusCode != http.StatusBadRequest {
			t.Errorf("session %q: status %d, want 400", s, res.StatusCode)
		}
	}
	if len(store.steps) != 0 {
		t.Errorf("a refused run saved %d steps", len(store.steps))
	}
}
