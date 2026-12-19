// Package worker holds a home lab worker's settings: where its Ollama is,
// the token callers must send, and how long one call may take.
//
// A worker serves models only to the tunnel (#303), so both ends stay on
// the machine: the worker listens on a loopback address, and so does the
// Ollama behind it. Loading refuses anything else.
package worker

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/3thanHead/consultancy/packages/go/config"
	"github.com/3thanHead/consultancy/packages/go/server"
)

// Defaults: Ollama's own address, and the worker's listen host.
const (
	DefaultOllamaURL  = "http://127.0.0.1:11434"
	DefaultListenHost = "127.0.0.1"
	DefaultTimeout    = 5 * time.Minute
)

// Settings configure the worker's proxy in front of Ollama.
type Settings struct {
	// OllamaURL is Ollama's address, with no path: http://127.0.0.1:11434.
	OllamaURL *url.URL
	// Token is the bearer token every model call must send. With no token,
	// the worker refuses every call.
	Token config.Secret
	// Timeout caps one call, including a streamed answer.
	Timeout time.Duration
}

// Load reads the settings from HOMELAB_WORKERS_OLLAMA_URL,
// HOMELAB_WORKERS_TOKEN and HOMELAB_WORKERS_TIMEOUT.
func Load() (Settings, error) {
	u, err := ParseOllamaURL(config.String("HOMELAB_WORKERS_OLLAMA_URL", DefaultOllamaURL))
	if err != nil {
		return Settings{}, fmt.Errorf("HOMELAB_WORKERS_OLLAMA_URL: %w", err)
	}
	raw := config.String("HOMELAB_WORKERS_TIMEOUT", DefaultTimeout.String())
	timeout, err := time.ParseDuration(raw)
	if err != nil || timeout <= 0 {
		return Settings{}, fmt.Errorf("HOMELAB_WORKERS_TIMEOUT is %q: use a positive duration such as 5m", raw)
	}
	return Settings{
		OllamaURL: u,
		Token:     config.SecretString("HOMELAB_WORKERS_TOKEN", ""),
		Timeout:   timeout,
	}, nil
}

// ParseOllamaURL accepts an http address on this machine, with no path,
// query or credentials.
func ParseOllamaURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%q isn't a URL: %w", raw, err)
	}
	if u.Scheme != "http" || u.Host == "" {
		return nil, fmt.Errorf("%q: use http://host:port", raw)
	}
	if !IsLoopback(u.Hostname()) {
		return nil, fmt.Errorf("%q: Ollama must listen only on this machine (127.0.0.1, ::1 or localhost)", raw)
	}
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.User != nil || u.Fragment != "" {
		return nil, fmt.Errorf("%q: give only the scheme, host and port", raw)
	}
	u.Path = ""
	return u, nil
}

// CheckListenHost refuses a listen host other machines could reach. An
// empty host would listen on every interface.
func CheckListenHost(host string) error {
	if !IsLoopback(host) {
		return fmt.Errorf("LISTEN_HOST is %q: the worker listens only on this machine (127.0.0.1, ::1 or localhost), and the tunnel reaches it there", host)
	}
	return nil
}

// IsLoopback reports whether host names this machine only.
func IsLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// OllamaCheck is a /readyz check: Ollama answers /api/version.
func OllamaCheck(client *http.Client, ollama *url.URL) server.Check {
	version := ollama.JoinPath("/api/version").String()
	return func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, version, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("ollama: %w", err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("ollama: /api/version answered %d", resp.StatusCode)
		}
		return nil
	}
}
