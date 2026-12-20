package leads

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/3thanHead/consultancy/apps/agents/internal/lead"
	"github.com/3thanHead/consultancy/apps/agents/internal/llm"
	"github.com/3thanHead/consultancy/apps/agents/internal/search"
)

// openAIServer is an OpenAI-compatible chat API, as Ollama serves, that
// plays a script of tool calls and a last text answer, and records what the
// agent sent.
func openAIServer(t *testing.T, steps []step) (*httptest.Server, func() [][]map[string]any) {
	t.Helper()
	var mu sync.Mutex
	var seen [][]map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []map[string]any `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("request: %v", err)
		}
		mu.Lock()
		n := len(seen)
		seen = append(seen, body.Messages)
		mu.Unlock()
		msg := map[string]any{"role": "assistant", "content": "Done."}
		if n < len(steps) {
			s := steps[n]
			if s.tool == "" {
				msg["content"] = s.text
			} else {
				args, _ := json.Marshal(s.args)
				msg["content"] = nil
				msg["tool_calls"] = []any{map[string]any{
					"id": "call_" + s.tool, "type": "function",
					"function": map[string]any{"name": s.tool, "arguments": string(args)},
				}}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": msg, "finish_reason": "stop"}}})
	}))
	t.Cleanup(srv.Close)
	return srv, func() [][]map[string]any {
		mu.Lock()
		defer mu.Unlock()
		return append([][]map[string]any(nil), seen...)
	}
}

// With AGENTS_MODEL=ollama there's no web search: a dry run checks the
// companies it was given, through read_website and save_lead (#536).
func TestDryRunWithAnOpenAICompatibleModel(t *testing.T) {
	site := acme(t)
	api, requests := openAIServer(t, []step{
		call("search_web", map[string]any{"query": "plumbers in Boise"}),
		call("read_website", map[string]any{"url": site.URL}),
		save(site.URL, "Custom business apps"),
		say("Acme Plumbing fits."),
	})
	m, err := llm.NewOpenAI(llm.OpenAIConfig{Provider: "ollama", BaseURL: api.URL + "/v1", Model: "llama3.2:3b", Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	store := lead.NewMemoryStore()
	a, err := New(Config{Model: llm.Limit(m, 0, 0), Search: search.Unavailable{}, Fetch: testFetcher(), Leads: store, Knowledge: testKnowledge})
	if err != nil {
		t.Fatal(err)
	}

	out := runAgent(t, a, `{"dry_run": true, "companies": [{"name": "Acme Plumbing", "website": "`+site.URL+`"}]}`)

	if len(out.Leads) != 1 || out.Leads[0].Outcome != outcomeCandidate || out.Leads[0].Name != "Acme Plumbing" {
		t.Fatalf("leads = %+v", out.Leads)
	}
	if out.Summary != "Acme Plumbing fits." || out.Stopped != "" || store.Calls() != 0 {
		t.Errorf("summary = %q, stopped = %q, lead service calls = %d", out.Summary, out.Stopped, store.Calls())
	}
	if out.Usage.ModelCalls != 4 || out.Usage.PagesRead != 1 {
		t.Errorf("usage = %+v", out.Usage)
	}

	reqs := requests()
	if len(reqs) != 4 {
		t.Fatalf("model got %d requests", len(reqs))
	}
	if first := reqs[0]; first[0]["role"] != "system" || !strings.Contains(first[0]["content"].(string), "Custom business apps") {
		t.Errorf("first message = %v", first[0])
	}
	// Each tool's result follows its call, with the call's ID; the search
	// tells the model why it can't search.
	results := map[string]string{}
	for _, msg := range reqs[3] {
		if msg["role"] == "tool" {
			results[msg["tool_call_id"].(string)] = msg["content"].(string)
		}
	}
	if !strings.Contains(results["call_search_web"], "web search isn't available") {
		t.Errorf("search result = %q", results["call_search_web"])
	}
	if !strings.Contains(results["call_read_website"], "whiteboard") {
		t.Errorf("read_website result = %q", results["call_read_website"])
	}
	if results["call_save_lead"] == "" {
		t.Errorf("no save_lead result in %v", reqs[3])
	}
}
