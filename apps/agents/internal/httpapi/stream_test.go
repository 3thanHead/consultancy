package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
	"github.com/3thanHead/consultancy/apps/agents/internal/agents/hello"
	"github.com/3thanHead/consultancy/apps/agents/internal/llm"
	"github.com/3thanHead/consultancy/apps/agents/internal/registry"
	"github.com/3thanHead/consultancy/apps/agents/internal/usage"
)

func serve(t *testing.T, agents ...agentkit.Agent) string {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	r, err := registry.New(log, agents...)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewRouter(r, usage.NewMemoryStore(), newFiles(t), log))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestStreamBeforeItStarts(t *testing.T) {
	url := newServer(t).URL
	for _, tt := range []struct {
		name, path, body string
		status           int
		want             string
	}{
		{"a model that doesn't stream", "hello/runs?stream=true", `{"message":"hi"}`, 200, "[answer]\nHello from the fake model. You said: \"hi\"\n[output]\n{\n  \"reply\": "},
		{"off", "hello/runs?stream=false", `{"message":"hi"}`, 200, `{"agent":"hello"`},
		{"bad value", "hello/runs?stream=maybe", `{"message":"hi"}`, 400, "stream must be true, false or events"},
		{"input error", "hello/runs?stream=true", `{"message":""}`, 400, "1 to 10000"},
		{"unknown agent", "nope/runs?stream=true", `{}`, 404, "no agent named nope"},
		{"fails first", "failing/runs?stream=true", `{}`, 502, "couldn't finish"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res, err := http.Post(url+"/v1/agents/"+tt.path, "application/json", strings.NewReader(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			b, _ := io.ReadAll(res.Body)
			if res.StatusCode != tt.status || !strings.HasPrefix(strings.TrimPrefix(string(b), `{"error":"`), tt.want) && !strings.Contains(string(b), tt.want) {
				t.Errorf("got %d %s, want %d with %s", res.StatusCode, b, tt.status, tt.want)
			}
		})
	}
}

// Each token must reach the caller before the model writes the next one.
func TestStreamSendsTokensAsTheyCome(t *testing.T) {
	next := make(chan struct{})
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, chunk := range []string{
			`{"choices":[{"delta":{"reasoning":"Hm.\n"}}]}`,
			`{"choices":[{"delta":{"content":"one\n"}}]}`,
			`{"choices":[{"delta":{"content":"two\n"},"finish_reason":"stop"}]}`,
			`[DONE]`,
		} {
			_, _ = io.WriteString(w, "data: "+chunk+"\n\n")
			_ = http.NewResponseController(w).Flush()
			select {
			case <-next:
			case <-r.Context().Done():
				return
			}
		}
	}))
	t.Cleanup(api.Close)
	m, err := llm.NewOpenAI(llm.OpenAIConfig{BaseURL: api.URL, Model: "m", Timeout: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	h, err := hello.New(llm.Limit(m, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, serve(t, h)+"/v1/agents/hello/runs?stream=1", strings.NewReader(`{"message":"count"}`))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := bufio.NewScanner(res.Body)
	for _, step := range [][]string{{"[thinking]", "Hm."}, {"[answer]", "one"}, {"two"}} {
		for _, want := range step {
			if !lines.Scan() || lines.Text() != want {
				t.Fatalf("line = %q (%v), want %q", lines.Text(), lines.Err(), want)
			}
		}
		next <- struct{}{} // only now may the model go on
	}
	close(next)
	var rest []string
	for lines.Scan() {
		rest = append(rest, lines.Text())
	}
	if len(rest) == 0 || rest[0] != "[output]" {
		t.Fatalf("rest = %q", rest)
	}
	var out hello.Output
	if err := json.Unmarshal([]byte(strings.Join(rest[1:], "\n")), &out); err != nil || out.Reply != "one\ntwo\n" {
		t.Errorf("output = %+v, %v", out, err)
	}
}

// emits sends events, then fails.
type emits struct{ m *llm.OpenAI }

func (emits) Info() agentkit.Info {
	return agentkit.Info{Name: "emits", Description: "d", Input: agentkit.InputSchema[struct{}]()}
}

func (e emits) Run(ctx context.Context, _ json.RawMessage) (any, error) {
	h, err := hello.New(e.m)
	if err != nil {
		return nil, err
	}
	if _, err := h.Run(ctx, json.RawMessage(`{"message":"hi"}`)); err == nil {
		return nil, errors.New("want an error")
	}
	return nil, errors.New("secret detail")
}

func TestStreamThatFailsHalfway(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"content":"Hel"}}]}`+"\n\n")
	}))
	t.Cleanup(api.Close)
	m, err := llm.NewOpenAI(llm.OpenAIConfig{BaseURL: api.URL, Model: "m", Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.Post(serve(t, emits{m})+"/v1/agents/emits/runs?stream=true", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if want := "[answer]\nHel\n[error] the agent couldn't finish the run\n"; string(b) != want {
		t.Errorf("got %q, want %q", b, want)
	}
}

func TestStreamWriter(t *testing.T) {
	rec := httptest.NewRecorder()
	s := &streamWriter{w: rec}
	for _, e := range []agentkit.StreamEvent{
		{Kind: agentkit.StreamThinking, Text: "Search"},
		{Kind: agentkit.StreamThinking, Text: " first."},
		{Kind: agentkit.StreamToolCall, Tool: "search_web", Text: `{"query":"plumbers"}`},
		{Kind: agentkit.StreamToolResult, Tool: "search_web"},
		{Kind: agentkit.StreamToolResult, Tool: "read_website", Note: "read acme.test: online booking no"},
		{Kind: agentkit.StreamToolResult, Tool: "read_website", Text: "the page answered 403"},
		{Kind: agentkit.StreamText, Text: "Do\x1b[2Jne\u009b1m.\n"},
	} {
		s.event(e)
	}
	s.output(map[string]string{"name": "Heating & Air"})
	want := `[thinking]
Search first.
[search_web] {"query":"plumbers"}
[search_web] done
[read_website] read acme.test: online booking no
[read_website] failed: the page answered 403
[answer]
Do[2Jne1m.
[output]
{
  "name": "Heating & Air"
}
`
	if got := rec.Body.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
