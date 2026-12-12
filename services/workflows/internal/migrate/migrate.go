// Package migrate applies a service's schema migrations with goose. Each
// service owns one Postgres schema, named after it, which holds its tables
// and goose's version table (<schema>.goose_db_version), so services never
// share tables or migration history.
//
// Move this package to pkg/migrate when a second service needs a database.
package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"

	"github.com/jackc/pgx/v5"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

var schemaName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Usage is the migrate command's help.
const Usage = `usage: migrate [up|down|status]
  up      apply every pending migration (the default)
  down    roll back the latest migration
  status  list each migration and whether it is applied`

// ErrPending means the database is behind the service's migrations.
var ErrPending = errors.New("the database has pending migrations")

// Run runs the migrate command args (see Usage) on schema's migrations in
// fsys, and writes what it did to out.
func Run(ctx context.Context, db *sql.DB, schema string, fsys fs.FS, args []string, out io.Writer) error {
	cmd := "up"
	if len(args) > 0 {
		cmd = args[0]
	}
	if len(args) > 1 {
		return fmt.Errorf("too many arguments\n%s", Usage)
	}
	switch cmd {
	case "up", "down", "status":
	default:
		return fmt.Errorf("unknown migrate command %q\n%s", cmd, Usage)
	}

	p, err := provider(db, schema, fsys)
	if err != nil {
		return err
	}
	// goose keeps its version table in the schema, so it must exist first.
	if _, err := db.ExecContext(ctx,
		"CREATE SCHEMA IF NOT EXISTS "+pgx.Identifier{schema}.Sanitize()); err != nil {
		return fmt.Errorf("create schema %s: %w", schema, err)
	}
	switch cmd {
	case "up":
		results, err := p.Up(ctx)
		for _, r := range results {
			fmt.Fprintln(out, r)
		}
		if err != nil {
			return fmt.Errorf("migrate %s up: %w", schema, err)
		}
		if len(results) == 0 {
			fmt.Fprintf(out, "%s: no pending migrations\n", schema)
		}
	case "down":
		r, err := p.Down(ctx)
		if r != nil {
			fmt.Fprintln(out, r)
		}
		if errors.Is(err, goose.ErrNoNextVersion) {
			fmt.Fprintf(out, "%s: no migrations to roll back\n", schema)
			return nil
		}
		if err != nil {
			return fmt.Errorf("migrate %s down: %w", schema, err)
		}
	case "status":
		statuses, err := p.Status(ctx)
		if err != nil {
			return fmt.Errorf("migrate %s status: %w", schema, err)
		}
		for _, s := range statuses {
			applied := ""
			if s.State == goose.StateApplied {
				applied = " at " + s.AppliedAt.UTC().Format("2006-01-02 15:04:05Z")
			}
			fmt.Fprintf(out, "%-8s %s%s\n", s.State, s.Source.Path, applied)
		}
	}
	return nil
}

// Check returns ErrPending, wrapped with the versions, when schema is behind
// the migrations in fsys. Services call it at startup, so they never run on
// an old schema. It only reads: it never creates the schema or goose's table.
func Check(ctx context.Context, db *sql.DB, schema string, fsys fs.FS) error {
	p, err := provider(db, schema, fsys)
	if err != nil {
		return err
	}
	sources := p.ListSources()
	target := sources[len(sources)-1].Version

	table := pgx.Identifier{schema, "goose_db_version"}.Sanitize()
	var exists bool
	if err := db.QueryRowContext(ctx,
		"SELECT to_regclass($1) IS NOT NULL", table).Scan(&exists); err != nil {
		return fmt.Errorf("read %s migration version: %w", schema, err)
	}
	var current int64
	if exists {
		if err := db.QueryRowContext(ctx,
			"SELECT COALESCE(max(version_id), 0) FROM "+table).Scan(&current); err != nil {
			return fmt.Errorf("read %s migration version: %w", schema, err)
		}
	}
	if current < target {
		return fmt.Errorf("%w: %s is at version %d of %d (run `make migrate-%s`)",
			ErrPending, schema, current, target, schema)
	}
	return nil
}

// provider returns a goose provider for schema's migrations in fsys, with
// goose's version table in the schema. A Postgres advisory lock lets only one
// migrate run at a time, so migrating needs a direct connection, not one
// through a transaction pooler.
func provider(db *sql.DB, schema string, fsys fs.FS) (*goose.Provider, error) {
	if !schemaName.MatchString(schema) {
		return nil, fmt.Errorf("schema %q is not a lowercase name", schema)
	}
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return nil, err
	}
	p, err := goose.NewProvider(goose.DialectPostgres, db, fsys,
		goose.WithTableName(schema+".goose_db_version"),
		goose.WithSessionLocker(locker),
		goose.WithDisableGlobalRegistry(true),
	)
	if err != nil {
		return nil, fmt.Errorf("load %s migrations: %w", schema, err)
	}
	return p, nil
}
