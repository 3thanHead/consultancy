// Package database is the database adapter. Its ping action checks that
// DATABASE_URL connects: the docker-compose Postgres locally, and the
// environment's Neon database in the cloud.
package database

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/3thanHead/consultancy/apps/workflows/internal/adapter"
	"github.com/3thanHead/consultancy/packages/go/config"
)

// ConnectTimeout bounds each connection. Neon scales an idle database to
// zero, and waking it takes a few seconds at most.
const ConnectTimeout = 30 * time.Second

// Adapter returns the database adapter for the database at url.
func Adapter(url config.Secret) adapter.Adapter {
	return adapter.Adapter{
		Name: "database",
		Actions: map[string]adapter.Action{
			"ping": {
				Description: "Connects to DATABASE_URL and returns which database answered.",
				Outputs:     []string{"database", "user", "server_version", "latency_ms"},
				Run: func(ctx context.Context, _ map[string]string) (map[string]string, error) {
					return ping(ctx, url)
				},
			},
		},
	}
}

// ping opens a connection for this run only, so a database that's down never
// stops the service from starting. Its errors never include the URL.
func ping(ctx context.Context, url config.Secret) (map[string]string, error) {
	if !url.IsSet() {
		return nil, errors.New("DATABASE_URL is not set")
	}
	cfg, err := pgx.ParseConfig(url.Reveal())
	if err != nil {
		return nil, errors.New("DATABASE_URL is not a valid Postgres connection string")
	}

	ctx, cancel := context.WithTimeout(ctx, ConnectTimeout)
	defer cancel()
	start := time.Now()
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		// pgx names the host, user and database, never the password.
		return nil, fmt.Errorf("connect to Postgres: %w", err)
	}
	defer conn.Close(context.WithoutCancel(ctx))

	var database, user, version string
	if err := conn.QueryRow(ctx, `select current_database(), current_user, current_setting('server_version')`).
		Scan(&database, &user, &version); err != nil {
		return nil, fmt.Errorf("query Postgres: %w", err)
	}
	return map[string]string{
		"database":       database,
		"user":           user,
		"server_version": version,
		"latency_ms":     strconv.FormatInt(time.Since(start).Milliseconds(), 10),
	}, nil
}
