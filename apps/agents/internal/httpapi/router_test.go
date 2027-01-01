package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
	"github.com/3thanHead/consultancy/apps/agents/internal/agents/hello"
	"github.com/3thanHead/consultancy/apps/agents/internal/llm"
	"github.com/3thanHead/consultancy/apps/agents/internal/registry"
	"github.com/3thanHead/consultancy/apps/agents/internal/usage"
)

type failing struct{}

func (failing) Info() agentkit.Info {
	return agentkit.Info{Name: "failing", Description: "always fails", Input: agentkit.InputSchema[struct{}]()}
}
func (failing) Run(context.Context, json.RawMessage) (any, error) {
	return nil, errors.New("model down")
}

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	h, err := hello.New(llm.Fake{})
	if err != nil {
		t.Fatal(err)
	}
	r, err := registry.New(slog.New(slog.NewTextHandler(io.Discard, nil)), h, failing{})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewRouter(r, usage.NewMemoryStore(), newFiles(t), slog.New(slog.NewTextHandler(io.Discard, nil))))
	t.Cleanup(srv.Close)
	return srv
}

func TestListAgents(t *testing.T) {
	res, err := http.Get(newServer(t).URL + "/v1/agents")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body struct{ Agents []agentkit.Info }
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK || len(body.Agents) != 2 || body.Agents[1].Name != "hello" {
		t.Errorf("got %d %+v", res.StatusCode, body)
	}
	if in := body.Agents[1].Input; in == nil || in.Properties["message"] == nil || len(in.Required) != 1 {
		t.Errorf("hello's input = %+v, want a schema that requires a message", in)
	}
}

func TestRun(t *testing.T) {
	srv := newServer(t)
	tests := []struct {
		name, path, body string
		status           int
		want             string
	}{
		{"hello", "/v1/agents/hello/runs", `{"message":"hi"}`, 200, `{"agent":"hello","output":{"reply":"Hello from the fake model. You said: \"hi\""}}`},
		{"unknown agent", "/v1/agents/nope/runs", `{"message":"hi"}`, 404, "no agent named nope"},
		{"agent's input error", "/v1/agents/hello/runs", `{"message":"  "}`, 400, "1 to 10000"},
		{"not JSON", "/v1/agents/hello/runs", `hi`, 400, "must be a JSON object"},
		{"not an object", "/v1/agents/hello/runs", `["hi"]`, 400, "must be a JSON object"},
		{"too big", "/v1/agents/hello/runs", `{"message":"` + strings.Repeat("a", maxBody) + `"}`, 400, "256 KiB"},
		{"agent fails", "/v1/agents/failing/runs", `{}`, 502, "couldn't finish"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := http.Post(srv.URL+tt.path, "application/json", strings.NewReader(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			b, _ := io.ReadAll(res.Body)
			if res.StatusCode != tt.status || !strings.Contains(string(b), tt.want) {
				t.Errorf("got %d %s, want %d containing %s", res.StatusCode, b, tt.status, tt.want)
			}
		})
	}
}
