package migrate

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/3thanHead/consultancy/services/workflows/internal/pgtest"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	url := pgtest.NewDatabase(t)
	pool, err := pgxpool.New(context.Background(), url.Reveal())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	db := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { db.Close() })
	return db
}

var twoMigrations = fstest.MapFS{
	"00001_create_things.sql": {Data: []byte(`-- +goose Up
CREATE TABLE app.things (id int PRIMARY KEY);
-- +goose Down
DROP TABLE app.things;
`)},
	"00002_add_name.sql": {Data: []byte(`-- +goose Up
ALTER TABLE app.things ADD COLUMN name text;
-- +goose Down
ALTER TABLE app.things DROP COLUMN name;
`)},
}

func run(t *testing.T, db *sql.DB, fsys fstest.MapFS, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := Run(context.Background(), db, "app", fsys, args, &out)
	return out.String(), err
}

func tableExists(t *testing.T, db *sql.DB, name string) bool {
	t.Helper()
	var ok bool
	if err := db.QueryRow("SELECT to_regclass($1) IS NOT NULL", name).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	return ok
}

func TestUpDownAndStatus(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()

	if err := Check(ctx, db, "app", twoMigrations); !errors.Is(err, ErrPending) {
		t.Fatalf("Check on an empty database = %v, want ErrPending", err)
	}
	if tableExists(t, db, "app.goose_db_version") {
		t.Fatal("Check created goose's table: it must only read")
	}

	out, err := run(t, db, twoMigrations) // no command means up
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "00001_create_things.sql") || !strings.Contains(out, "00002_add_name.sql") {
		t.Errorf("up output doesn't list both migrations:\n%s", out)
	}
	if !tableExists(t, db, "app.things") || !tableExists(t, db, "app.goose_db_version") {
		t.Fatal("up didn't create the table and goose's version table in the schema")
	}
	if tableExists(t, db, "public.goose_db_version") {
		t.Error("goose's version table is in public, not the service's schema")
	}
	if err := Check(ctx, db, "app", twoMigrations); err != nil {
		t.Fatalf("Check after up = %v", err)
	}

	out, err = run(t, db, twoMigrations, "up")
	if err != nil || !strings.Contains(out, "no pending migrations") {
		t.Errorf("up again = %q, %v; want no pending migrations", out, err)
	}

	out, err = run(t, db, twoMigrations, "down")
	if err != nil || !strings.Contains(out, "00002_add_name.sql") {
		t.Fatalf("down = %q, %v; want 00002 rolled back", out, err)
	}
	if err := Check(ctx, db, "app", twoMigrations); !errors.Is(err, ErrPending) ||
		!strings.Contains(err.Error(), "version 1 of 2") {
		t.Errorf("Check after down = %v, want pending at version 1 of 2", err)
	}

	out, err = run(t, db, twoMigrations, "status")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "applied  00001_create_things.sql at ") ||
		!strings.Contains(out, "pending  00002_add_name.sql") {
		t.Errorf("status output:\n%s", out)
	}

	if _, err := run(t, db, twoMigrations, "down"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, db, twoMigrations, "down")
	if err != nil || !strings.Contains(out, "no migrations to roll back") {
		t.Errorf("down with nothing applied = %q, %v", out, err)
	}
	if tableExists(t, db, "app.things") {
		t.Error("rolling every migration back left app.things")
	}
}

func TestAFailedMigrationLeavesTheVersionUnchanged(t *testing.T) {
	db := testDB(t)
	broken := fstest.MapFS{
		"00001_create_things.sql": twoMigrations["00001_create_things.sql"],
		"00002_broken.sql": {Data: []byte(`-- +goose Up
CREATE TABLE app.half (id int);
ALTER TABLE app.no_such_table ADD COLUMN x int;
-- +goose Down
`)},
	}
	if _, err := run(t, db, broken, "up"); err == nil {
		t.Fatal("up with a broken migration succeeded")
	}
	if tableExists(t, db, "app.half") {
		t.Error("the broken migration's first statement was kept: it should roll back as a whole")
	}
	err := Check(context.Background(), db, "app", broken)
	if !errors.Is(err, ErrPending) || !strings.Contains(err.Error(), "version 1 of 2") {
		t.Errorf("Check after a failed migration = %v, want pending at version 1 of 2", err)
	}
}

func TestSchemasAreSeparate(t *testing.T) {
	db := testDB(t)
	other := fstest.MapFS{"00001_create_others.sql": {Data: []byte(`-- +goose Up
CREATE TABLE other.others (id int);
-- +goose Down
DROP TABLE other.others;
`)}}
	if _, err := run(t, db, twoMigrations, "up"); err != nil {
		t.Fatal(err)
	}
	if err := Run(context.Background(), db, "other", other, nil, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := Check(context.Background(), db, "app", twoMigrations); err != nil {
		t.Errorf("another schema's migrations changed app's version: %v", err)
	}
}

func TestBadInput(t *testing.T) {
	var db *sql.DB // never reached: input is checked first
	for _, tc := range []struct {
		schema string
		args   []string
		want   string
	}{
		{"app", []string{"sideways"}, `unknown migrate command "sideways"`},
		{"app", []string{"up", "now"}, "too many arguments"},
		{"App; DROP SCHEMA public", []string{"up"}, "not a lowercase name"},
	} {
		err := Run(context.Background(), db, tc.schema, twoMigrations, tc.args, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Run(%q, %q) = %v, want %q", tc.schema, tc.args, err, tc.want)
		}
	}
}
