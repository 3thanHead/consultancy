package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
	"github.com/3thanHead/consultancy/apps/agents/internal/llm"
)

func TestEventsStream(t *testing.T) {
	res, err := http.Post(newServer(t).URL+"/v1/agents/hello/runs?stream=events", "application/json", strings.NewReader(`{"message":"hi"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	want := `{"type":"answer","text":"Hello from the fake model. You said: \"hi\""}
{"type":"output","output":{"reply":"Hello from the fake model. You said: \"hi\""}}
`
	if res.StatusCode != http.StatusOK || string(b) != want {
		t.Errorf("got %d:\n%s\nwant:\n%s", res.StatusCode, b, want)
	}
	if ct := res.Header.Get("Content-Type"); ct != "application/x-ndjson" {
		t.Errorf("Content-Type = %q", ct)
	}
	if res.Header.Get("X-Accel-Buffering") != "no" {
		t.Error("a proxy may buffer the stream: no X-Accel-Buffering: no")
	}
}

func TestEventsStreamErrors(t *testing.T) {
	url := newServer(t).URL
	for _, tt := range []struct {
		name, path, body string
		status           int
	}{
		{"input error", "hello/runs?stream=events", `{"message":""}`, 400},
		{"unknown agent", "nope/runs?stream=events", `{}`, 404},
		{"fails first", "failing/runs?stream=events", `{}`, 502},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res, err := http.Post(url+"/v1/agents/"+tt.path, "application/json", strings.NewReader(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			var body struct{ Error string }
			if err := json.NewDecoder(res.Body).Decode(&body); err != nil || res.StatusCode != tt.status || body.Error == "" {
				t.Errorf("got %d %+v (%v), want %d with an error", res.StatusCode, body, err, tt.status)
			}
		})
	}
}

func TestEventsStreamThatFailsHalfway(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"content":"Hel"}}]}`+"\n\n")
	}))
	t.Cleanup(api.Close)
	m, err := llm.NewOpenAI(llm.OpenAIConfig{BaseURL: api.URL, Model: "m", Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.Post(serve(t, emits{m})+"/v1/agents/emits/runs?stream=events", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	want := `{"type":"answer","text":"Hel"}
{"type":"error","error":"the agent couldn't finish the run"}
`
	if string(b) != want {
		t.Errorf("got %q, want %q", b, want)
	}
}

func TestEventWriter(t *testing.T) {
	rec := httptest.NewRecorder()
	s := &eventWriter{w: rec}
	for _, e := range []agentkit.StreamEvent{
		{Kind: agentkit.StreamThinking, Text: "Search first."},
		{Kind: agentkit.StreamToolCall, Tool: "search_web", Text: `{"query":"plumbers"}`},
		{Kind: agentkit.StreamToolCall, Tool: "odd", Text: `not json`},
		{Kind: agentkit.StreamToolResult, Tool: "search_web"},
		{Kind: agentkit.StreamToolResult, Tool: "read_website", Note: "read acme.test: online booking no"},
		{Kind: agentkit.StreamToolResult, Tool: "read_website", Text: "the page answered 403"},
		{Kind: agentkit.StreamText, Text: "Done <b>\x1b[2J"},
	} {
		s.event(e)
	}
	s.output(map[string]string{"name": "Heating & Air"})
	want := `{"type":"thinking","text":"Search first."}
{"type":"tool_call","tool":"search_web","args":{"query":"plumbers"}}
{"type":"tool_call","tool":"odd","args":{}}
{"type":"tool_result","tool":"search_web"}
{"type":"tool_result","tool":"read_website","note":"read acme.test: online booking no"}
{"type":"tool_result","tool":"read_website","error":"the page answered 403"}
{"type":"answer","text":"Done \u003cb\u003e\u001b[2J"}
{"type":"output","output":{"name":"Heating \u0026 Air"}}
`
	if got := rec.Body.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
