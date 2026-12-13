package database

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/3thanHead/consultancy/packages/go/config"
)

func TestPingWithoutURL(t *testing.T) {
	if _, err := ping(context.Background(), config.Secret{}); err == nil {
		t.Error("ping with no DATABASE_URL succeeded")
	}
}

// Runs only when TEST_DATABASE_URL is set, like the Postgres store's tests.
func TestPing(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	out, err := Adapter(config.NewSecret(url)).Actions["ping"].Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"database", "user", "server_version", "latency_ms"} {
		if out[k] == "" {
			t.Errorf("output %s is empty", k)
		}
	}
}

func TestErrorsLeaveOutTheURL(t *testing.T) {
	for _, url := range []string{
		"not a url ::: hunter2",
		"postgres://app:hunter2@127.0.0.1:1/consultancy?sslmode=disable&connect_timeout=2",
	} {
		_, err := ping(context.Background(), config.NewSecret(url))
		if err == nil {
			t.Fatalf("ping %q succeeded", url)
		}
		if strings.Contains(err.Error(), "hunter2") {
			t.Errorf("error shows the password: %v", err)
		}
	}
}
