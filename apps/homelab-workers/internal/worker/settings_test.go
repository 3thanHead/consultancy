package worker

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("HOMELAB_WORKERS_OLLAMA_URL", "")
	t.Setenv("HOMELAB_WORKERS_TOKEN", "")
	t.Setenv("HOMELAB_WORKERS_TIMEOUT", "")
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.OllamaURL.String(); got != DefaultOllamaURL {
		t.Errorf("OllamaURL = %q, want %q", got, DefaultOllamaURL)
	}
	if s.Token.IsSet() {
		t.Error("Token is set, want unset")
	}
	if s.Timeout != DefaultTimeout {
		t.Errorf("Timeout = %v, want %v", s.Timeout, DefaultTimeout)
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("HOMELAB_WORKERS_OLLAMA_URL", "http://localhost:11500/")
	t.Setenv("HOMELAB_WORKERS_TOKEN", "s3cret")
	t.Setenv("HOMELAB_WORKERS_TIMEOUT", "90s")
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.OllamaURL.String(); got != "http://localhost:11500" {
		t.Errorf("OllamaURL = %q, want the URL without its trailing slash", got)
	}
	if s.Token.Reveal() != "s3cret" {
		t.Error("Token wasn't read")
	}
	if got := fmt.Sprint(s); got == "" || strings.Contains(got, "s3cret") {
		t.Errorf("printing Settings shows the token: %s", got)
	}
	if s.Timeout != 90*time.Second {
		t.Errorf("Timeout = %v, want 90s", s.Timeout)
	}
}

func TestLoadRejects(t *testing.T) {
	for _, tc := range []struct{ name, url, timeout string }{
		{"Ollama on another machine", "http://192.168.1.20:11434", ""},
		{"Ollama on every interface", "http://0.0.0.0:11434", ""},
		{"a hostname", "http://ollama.lan:11434", ""},
		{"https", "https://127.0.0.1:11434", ""},
		{"a path", "http://127.0.0.1:11434/v1", ""},
		{"credentials", "http://user:pass@127.0.0.1:11434", ""},
		{"a bad timeout", "", "soon"},
		{"a zero timeout", "", "0s"},
		{"a negative timeout", "", "-1m"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOMELAB_WORKERS_OLLAMA_URL", tc.url)
			t.Setenv("HOMELAB_WORKERS_TIMEOUT", tc.timeout)
			if _, err := Load(); err == nil {
				t.Error("Load succeeded, want an error")
			}
		})
	}
}

func TestCheckListenHost(t *testing.T) {
	for host, ok := range map[string]bool{
		"127.0.0.1":   true,
		"127.0.0.2":   true,
		"::1":         true,
		"localhost":   true,
		"":            false, // every interface
		"0.0.0.0":     false,
		"::":          false,
		"192.168.1.5": false,
		"laptop.lan":  false,
	} {
		if err := CheckListenHost(host); (err == nil) != ok {
			t.Errorf("CheckListenHost(%q) = %v, want ok=%v", host, err, ok)
		}
	}
}

func TestOllamaCheck(t *testing.T) {
	status := http.StatusOK
	ollama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/version" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
	}))
	defer ollama.Close()
	u, _ := url.Parse(ollama.URL)
	check := OllamaCheck(ollama.Client(), u)

	if err := check(context.Background()); err != nil {
		t.Errorf("check with Ollama up = %v, want nil", err)
	}
	status = http.StatusInternalServerError
	if err := check(context.Background()); err == nil {
		t.Error("check with Ollama failing = nil, want an error")
	}
	ollama.Close()
	if err := check(context.Background()); err == nil {
		t.Error("check with Ollama down = nil, want an error")
	}
}
