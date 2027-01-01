package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/3thanHead/consultancy/apps/agents/internal/registry"
	"github.com/3thanHead/consultancy/apps/agents/internal/usage"
	"github.com/3thanHead/consultancy/packages/go/storage"
)

// newFiles is an empty store in a test folder.
func newFiles(t *testing.T) storage.Store {
	t.Helper()
	s, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFiles(t *testing.T) {
	files := newFiles(t)
	put := func(key, contentType, body string) {
		t.Helper()
		if _, err := files.Put(context.Background(), key, strings.NewReader(body), storage.PutOptions{ContentType: contentType}); err != nil {
			t.Fatal(err)
		}
	}
	put("images/2027/01/01/a.png", "image/png", "png bytes")
	put("images/page.html", "text/html", "<script>alert(1)</script>")

	r, err := registry.New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewRouter(r, usage.NewMemoryStore(), files, slog.New(slog.NewTextHandler(io.Discard, nil))))
	t.Cleanup(srv.Close)

	get := func(path string) (*http.Response, string) {
		t.Helper()
		res, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res, string(body)
	}

	t.Run("serves a picture inline", func(t *testing.T) {
		res, body := get("/v1/agents/files/images/2027/01/01/a.png")
		if res.StatusCode != http.StatusOK || body != "png bytes" {
			t.Fatalf("got %d %q", res.StatusCode, body)
		}
		if ct := res.Header.Get("Content-Type"); ct != "image/png" {
			t.Errorf("Content-Type = %q", ct)
		}
		if res.Header.Get("Content-Disposition") != "" || res.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("headers = %v", res.Header)
		}
	})
	t.Run("downloads anything else", func(t *testing.T) {
		res, _ := get("/v1/agents/files/images/page.html")
		if ct := res.Header.Get("Content-Type"); ct != "application/octet-stream" {
			t.Errorf("Content-Type = %q, want application/octet-stream", ct)
		}
		if res.Header.Get("Content-Disposition") != "attachment" || !strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox") {
			t.Errorf("headers = %v", res.Header)
		}
	})
	t.Run("missing", func(t *testing.T) {
		if res, _ := get("/v1/agents/files/images/nope.png"); res.StatusCode != http.StatusNotFound {
			t.Errorf("got %d, want 404", res.StatusCode)
		}
	})
	t.Run("a key that climbs out", func(t *testing.T) {
		for _, p := range []string{"/v1/agents/files/images/%2e%2e/%2e%2e/etc/passwd", "/v1/agents/files/.meta/images/page.html.json"} {
			if res, _ := get(p); res.StatusCode != http.StatusNotFound {
				t.Errorf("%s: got %d, want 404", p, res.StatusCode)
			}
		}
	})
}
