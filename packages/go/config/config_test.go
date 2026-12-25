package config

import (
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("APP_ENV", "")
	cfg := Load("test", 9999)
	if cfg.Port != 9999 {
		t.Errorf("Port = %d, want 9999", cfg.Port)
	}
	if cfg.Env != "development" {
		t.Errorf("Env = %q, want development", cfg.Env)
	}
	if cfg.ShutdownTimeout != 10*time.Second {
		t.Errorf("ShutdownTimeout = %v, want 10s", cfg.ShutdownTimeout)
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("PORT", "1234")
	t.Setenv("APP_ENV", "production")
	cfg := Load("test", 9999)
	if cfg.Port != 1234 {
		t.Errorf("Port = %d, want 1234", cfg.Port)
	}
	if cfg.Env != "production" {
		t.Errorf("Env = %q, want production", cfg.Env)
	}
}

func TestAddr(t *testing.T) {
	for _, tc := range []struct{ host, want string }{
		{"", ":9999"},
		{"127.0.0.1", "127.0.0.1:9999"},
		{"::1", "[::1]:9999"},
	} {
		t.Setenv("LISTEN_HOST", tc.host)
		t.Setenv("PORT", "")
		if got := Load("test", 9999).Addr(); got != tc.want {
			t.Errorf("LISTEN_HOST=%q: Addr() = %q, want %q", tc.host, got, tc.want)
		}
	}
}
