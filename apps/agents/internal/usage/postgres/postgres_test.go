package postgres

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/3thanHead/consultancy/apps/agents/internal/usage"
	"github.com/3thanHead/consultancy/apps/agents/internal/usage/usagetest"
	"github.com/3thanHead/consultancy/packages/go/config"
)

func TestStore(t *testing.T) {
	usagetest.TestStore(t, func(t *testing.T) usage.Store {
		url, name := newDatabase(t)
		migrate(t, url, name)
		s, err := open(context.Background(), url, name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)
		return s
	})
}
func TestOpenNeedsMigrations(t *testing.T) {
	url, name := newDatabase(t)
	for _, db := range []string{name, name + "_missing"} {
		if _, err := open(context.Background(), url, db); err == nil || !strings.Contains(err.Error(), "make migrate") {
			t.Errorf("open(%s) = %v, want it to say to migrate", db, err)
		}
	}
}

func TestOpenErrorsLeaveOutTheURL(t *testing.T) {
	for _, url := range []string{
		"",
		"postgres://app:hunter2@host:notaport/db",
		"postgres://app:hunter2@127.0.0.1:1/db?sslmode=disable&connect_timeout=1",
	} {
		_, err := Open(context.Background(), config.NewSecret(url))
		if err == nil || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("Open = %v, want an error without the password", err)
		}
	}
}

// newDatabase creates an empty database on the server at TEST_DATABASE_URL
// and drops it when the test ends. It skips the test when that's unset.
func newDatabase(t *testing.T) (config.Secret, string) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	name := "test_" + strings.ToLower(rand.Text())
	exec := func(sql string) error {
		conn, err := pgx.Connect(context.Background(), url)
		if err != nil {
			return err
		}
		defer conn.Close(context.Background())
		_, err = conn.Exec(context.Background(), sql)
		return err
	}
	if err := exec("CREATE DATABASE " + name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := exec("DROP DATABASE " + name + " WITH (FORCE)"); err != nil {
			t.Error(err)
		}
	})
	return config.NewSecret(url), name
}

// migrate applies the service's migrations, as `make migrate` does.
func migrate(t *testing.T, url config.Secret, name string) {
	t.Helper()
	ctx := context.Background()
	cfg, err := pgx.ParseConfig(url.Reveal())
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database = name
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	files, _ := filepath.Glob("../../../migrations/*.sql")
	if len(files) == 0 {
		t.Fatal("no migrations found")
	}
	for _, f := range files {
		sql, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
	}
}
