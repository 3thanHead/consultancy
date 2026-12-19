package httpapi

import (
	"bufio"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/3thanHead/consultancy/apps/homelab-workers/internal/worker"
	"github.com/3thanHead/consultancy/packages/go/config"
)

const token = "test-token"

// fakeOllama records what reaches Ollama.
type fakeOllama struct {
	*httptest.Server
	calls atomic.Int32
	last  atomic.Pointer[http.Request]
	body  atomic.Pointer[string]
}

func newFakeOllama(t *testing.T, handler http.HandlerFunc) *fakeOllama {
	t.Helper()
	f := &fakeOllama{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		b, _ := io.ReadAll(r.Body)
		s := string(b)
		f.body.Store(&s)
		f.last.Store(r.Clone(r.Context()))
		if handler != nil {
			handler(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	t.Cleanup(f.Close)
	return f
}

func settings(t *testing.T, ollama string, tok string, timeout time.Duration) worker.Settings {
	t.Helper()
	u, err := url.Parse(ollama)
	if err != nil {
		t.Fatal(err)
	}
	return worker.Settings{OllamaURL: u, Token: config.NewSecret(tok), Timeout: timeout}
}

func newWorker(t *testing.T, s worker.Settings) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(NewRouter(s, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	return srv
}

func call(t *testing.T, srv *httptest.Server, method, path, auth, body string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func TestRefusesCallsWithoutTheToken(t *testing.T) {
	ollama := newFakeOllama(t, nil)
	srv := newWorker(t, settings(t, ollama.URL, token, time.Minute))

	for name, auth := range map[string]string{
		"no header":          "",
		"wrong token":        "Bearer nope",
		"token prefix":       "Bearer test",
		"token with suffix":  "Bearer test-token-and-more",
		"basic auth":         "Basic dGVzdC10b2tlbg==",
		"token without type": token,
		"empty bearer":       "Bearer ",
	} {
		t.Run(name, func(t *testing.T) {
			resp, body := call(t, srv, http.MethodPost, "/v1/chat/completions", auth, `{}`)
			if resp.StatusCode != http.StatusUnauthorized {
				t.Errorf("status = %d, want 401", resp.StatusCode)
			}
			if !strings.HasPrefix(resp.Header.Get("WWW-Authenticate"), "Bearer") {
				t.Errorf("WWW-Authenticate = %q, want a Bearer challenge", resp.Header.Get("WWW-Authenticate"))
			}
			if !strings.Contains(body, `"error"`) {
				t.Errorf("body = %s, want a JSON error", body)
			}
		})
	}
	// Even a path it doesn't serve says 401, not 404, so callers without the
	// token learn nothing about what's behind it.
	if resp, _ := call(t, srv, http.MethodPost, "/api/pull", "", `{}`); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("/api/pull without a token: status = %d, want 401", resp.StatusCode)
	}
	if n := ollama.calls.Load(); n != 0 {
		t.Errorf("Ollama got %d calls, want none", n)
	}
}

func TestRefusesEveryCallWithNoTokenSet(t *testing.T) {
	ollama := newFakeOllama(t, nil)
	srv := newWorker(t, settings(t, ollama.URL, "", time.Minute))

	for _, auth := range []string{"", "Bearer ", "Bearer anything"} {
		resp, _ := call(t, srv, http.MethodPost, "/v1/chat/completions", auth, `{}`)
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("auth %q: status = %d, want 503", auth, resp.StatusCode)
		}
	}
	if n := ollama.calls.Load(); n != 0 {
		t.Errorf("Ollama got %d calls, want none", n)
	}
}

func TestProxiesModelCalls(t *testing.T) {
	ollama := newFakeOllama(t, nil)
	srv := newWorker(t, settings(t, ollama.URL, token, time.Minute))

	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/v1/chat/completions"},
		{http.MethodPost, "/v1/completions"},
		{http.MethodPost, "/v1/embeddings"},
		{http.MethodGet, "/v1/models"},
		{http.MethodGet, "/v1/models/gemma3:12b"},
		{http.MethodGet, "/v1/models/hf.co/org/model:Q4_K_M"},
		{http.MethodPost, "/api/chat"},
		{http.MethodPost, "/api/generate"},
		{http.MethodPost, "/api/embed"},
		{http.MethodPost, "/api/embeddings"},
		{http.MethodGet, "/api/tags"},
		{http.MethodPost, "/api/show"},
		{http.MethodGet, "/api/ps"},
		{http.MethodGet, "/api/version"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			body := `{"model":"gemma3:12b","messages":[{"role":"user","content":"hi"}]}`
			resp, got := call(t, srv, tc.method, tc.path+"?q=1", "bearer "+token, body)
			if resp.StatusCode != http.StatusOK || got != `{"ok":true}` {
				t.Fatalf("status = %d, body = %s; want Ollama's answer", resp.StatusCode, got)
			}
			r := ollama.last.Load()
			if r.Method != tc.method || r.URL.Path != tc.path || r.URL.RawQuery != "q=1" {
				t.Errorf("Ollama got %s %s?%s, want %s %s?q=1", r.Method, r.URL.Path, r.URL.RawQuery, tc.method, tc.path)
			}
			if a := r.Header.Get("Authorization"); a != "" {
				t.Errorf("Ollama got Authorization %q, want it removed", a)
			}
			// Ollama, on loopback, accepts only local Host headers.
			if want := strings.TrimPrefix(ollama.URL, "http://"); r.Host != want {
				t.Errorf("Ollama got Host %q, want %q", r.Host, want)
			}
			if tc.method == http.MethodPost && *ollama.body.Load() != body {
				t.Errorf("Ollama got body %q, want %q", *ollama.body.Load(), body)
			}
		})
	}
}

func TestRefusesModelManagementAndOtherPaths(t *testing.T) {
	ollama := newFakeOllama(t, nil)
	srv := newWorker(t, settings(t, ollama.URL, token, time.Minute))

	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/api/pull"},
		{http.MethodPost, "/api/push"},
		{http.MethodPost, "/api/create"},
		{http.MethodPost, "/api/copy"},
		{http.MethodDelete, "/api/delete"},
		{http.MethodPost, "/api/blobs/sha256:abc"},
		{http.MethodHead, "/api/blobs/sha256:abc"},
		{http.MethodGet, "/"},
		{http.MethodGet, "/api"},
		{http.MethodGet, "/v1/models/"},
		{http.MethodDelete, "/v1/models/gemma3:12b"},
		{http.MethodPost, "/api/chat/../pull"},
		{http.MethodPost, "/api//chat"},
		{http.MethodPost, "/api/chat/"},
		{http.MethodPost, "/api%2Fpull"},
		{http.MethodPost, "/api/%70ull"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			resp, _ := call(t, srv, tc.method, tc.path, "Bearer "+token, `{}`)
			if resp.StatusCode != http.StatusNotFound {
				t.Errorf("status = %d, want 404", resp.StatusCode)
			}
		})
	}
	if n := ollama.calls.Load(); n != 0 {
		t.Errorf("Ollama got %d calls, want none", n)
	}
}

func TestStreamsAnswers(t *testing.T) {
	release := make(chan struct{})
	ollama := newFakeOllama(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = io.WriteString(w, `{"message":{"content":"Hel"},"done":false}`+"\n")
		w.(http.Flusher).Flush()
		<-release // Ollama is still generating.
		_, _ = io.WriteString(w, `{"message":{"content":"lo"},"done":true}`+"\n")
	})
	srv := newWorker(t, settings(t, ollama.URL, token, time.Minute))

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/chat", strings.NewReader(`{"stream":true}`))
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	lines := bufio.NewScanner(resp.Body)
	first := make(chan string, 1)
	go func() {
		if lines.Scan() {
			first <- lines.Text()
		}
		close(first)
	}()
	select {
	case line := <-first:
		var chunk struct{ Done bool }
		if err := json.Unmarshal([]byte(line), &chunk); err != nil || chunk.Done {
			t.Errorf("first chunk = %q, want the first, unfinished chunk", line)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the first chunk didn't arrive while Ollama was still generating")
	}
	close(release)
	if !lines.Scan() || !strings.Contains(lines.Text(), `"done":true`) {
		t.Errorf("second chunk = %q, want the last chunk", lines.Text())
	}
}

func TestOllamaDown(t *testing.T) {
	ollama := newFakeOllama(t, nil)
	ollama.Close()
	srv := newWorker(t, settings(t, ollama.URL, token, time.Minute))

	resp, body := call(t, srv, http.MethodGet, "/v1/models", "Bearer "+token, "")
	if resp.StatusCode != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", resp.StatusCode)
	}
	if !strings.Contains(body, "unavailable") {
		t.Errorf("body = %s, want it to say Ollama is unavailable", body)
	}
}

func TestTimesOutSlowCalls(t *testing.T) {
	ollama := newFakeOllama(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	})
	srv := newWorker(t, settings(t, ollama.URL, token, 100*time.Millisecond))

	resp, _ := call(t, srv, http.MethodPost, "/api/chat", "Bearer "+token, `{}`)
	if resp.StatusCode != http.StatusGatewayTimeout {
		t.Errorf("status = %d, want 504", resp.StatusCode)
	}
}

// A model's answer may take longer than the server's write timeout (30s in
// server.Run); the call's own timeout applies instead.
func TestAnswersOutlastTheServerWriteTimeout(t *testing.T) {
	ollama := newFakeOllama(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		_, _ = io.WriteString(w, `{"ok":true}`)
	})
	srv := httptest.NewUnstartedServer(NewRouter(settings(t, ollama.URL, token, 5*time.Second), slog.New(slog.DiscardHandler)))
	srv.Config.WriteTimeout = 100 * time.Millisecond
	srv.Start()
	t.Cleanup(srv.Close)

	resp, body := call(t, srv, http.MethodPost, "/api/chat", "Bearer "+token, `{}`)
	if resp.StatusCode != http.StatusOK || body != `{"ok":true}` {
		t.Errorf("status = %d, body = %q; want the full answer", resp.StatusCode, body)
	}
}

// A large body over a slow tunnel may take longer to arrive than the
// server's read timeout (15s in server.Run); the call's own timeout applies
// instead.
func TestSlowBodiesOutlastTheServerReadTimeout(t *testing.T) {
	ollama := newFakeOllama(t, nil)
	srv := httptest.NewUnstartedServer(NewRouter(settings(t, ollama.URL, token, 5*time.Second), slog.New(slog.DiscardHandler)))
	srv.Config.ReadTimeout = 200 * time.Millisecond
	srv.Start()
	t.Cleanup(srv.Close)

	body, slow := io.Pipe()
	go func() {
		_, _ = io.WriteString(slow, `{"model":"gemma3:12b",`)
		time.Sleep(600 * time.Millisecond) // the rest is still on its way
		_, _ = io.WriteString(slow, `"messages":[]}`)
		_ = slow.Close()
	}()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/chat", body)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
	if got := *ollama.body.Load(); got != `{"model":"gemma3:12b","messages":[]}` {
		t.Errorf("Ollama got body %q, want all of it", got)
	}
}

func TestRefusesLargeBodies(t *testing.T) {
	ollama := newFakeOllama(t, nil)
	srv := newWorker(t, settings(t, ollama.URL, token, time.Minute))

	resp, _ := call(t, srv, http.MethodPost, "/api/chat", "Bearer "+token, strings.Repeat("x", maxBody+1))
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want 413", resp.StatusCode)
	}
}
