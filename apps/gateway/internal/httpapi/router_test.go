package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func nobody(*http.Request) (string, bool) { return "", false }

type fakeTokens struct{ audiences []string }

func (f *fakeTokens) Token(_ context.Context, audience string) (string, error) {
	f.audiences = append(f.audiences, audience)
	return "test-token", nil
}

func TestProxiesToUpstream(t *testing.T) {
	var got *http.Request
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	tokens := &fakeTokens{}
	router, err := NewRouter(Upstreams{Workflows: upstream.URL, Lead: upstream.URL, Agents: upstream.URL, Intake: upstream.URL}, tokens, nobody, Edge{})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "http://gateway.example/api/v1/workflows", nil)
	req.Header.Set("Authorization", "Bearer user-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got.URL.Path != "/v1/workflows" {
		t.Errorf("upstream path = %q, want /v1/workflows", got.URL.Path)
	}
	wantHost := mustHost(t, upstream.URL)
	if got.Host != wantHost {
		t.Errorf("upstream Host = %q, want %q", got.Host, wantHost)
	}
	if h := got.Header.Get("X-Serverless-Authorization"); h != "Bearer test-token" {
		t.Errorf("X-Serverless-Authorization = %q, want Bearer test-token", h)
	}
	if h := got.Header.Get("Authorization"); h != "Bearer user-token" {
		t.Errorf("Authorization = %q, want end-user header passed through", h)
	}
	if len(tokens.audiences) != 1 || tokens.audiences[0] != upstream.URL {
		t.Errorf("token audiences = %v, want [%s]", tokens.audiences, upstream.URL)
	}
}

func TestNoTokenSourceSendsNoServerlessAuth(t *testing.T) {
	var got *http.Request
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
	}))
	defer upstream.Close()

	router, err := NewRouter(Upstreams{Workflows: upstream.URL, Lead: upstream.URL, Agents: upstream.URL, Intake: upstream.URL}, nil, nobody, Edge{})
	if err != nil {
		t.Fatal(err)
	}
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/workflows", nil))
	if h := got.Header.Get("X-Serverless-Authorization"); h != "" {
		t.Errorf("X-Serverless-Authorization = %q, want empty", h)
	}
}

func TestInvalidUpstream(t *testing.T) {
	if _, err := NewRouter(Upstreams{Workflows: "not a url"}, nil, nobody, Edge{}); err == nil {
		t.Fatal("expected error for invalid upstream URL")
	}
}

func TestMetadataTokenSourceCaches(t *testing.T) {
	calls := 0
	md := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Metadata-Flavor") != "Google" {
			t.Errorf("missing Metadata-Flavor header")
		}
		if aud := r.URL.Query().Get("audience"); aud != "https://workflows.run.app" {
			t.Errorf("audience = %q", aud)
		}
		_, _ = w.Write([]byte("tok\n"))
	}))
	defer md.Close()

	now := time.Unix(0, 0)
	s := NewMetadataTokenSource()
	s.metadataURL = md.URL
	s.now = func() time.Time { return now }

	for range 2 {
		tok, err := s.Token(context.Background(), "https://workflows.run.app")
		if err != nil || tok != "tok" {
			t.Fatalf("Token = %q, %v", tok, err)
		}
	}
	if calls != 1 {
		t.Errorf("metadata calls = %d, want 1 (cached)", calls)
	}

	now = now.Add(tokenTTL + time.Second)
	if _, err := s.Token(context.Background(), "https://workflows.run.app"); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Errorf("metadata calls = %d, want 2 after expiry", calls)
	}
}

func mustHost(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u.Host
}
