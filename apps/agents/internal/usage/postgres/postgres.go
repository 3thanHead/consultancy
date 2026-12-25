// Package postgres keeps each session's token total in the agents
// database, which `make migrate` creates (apps/agents/migrations).
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/3thanHead/consultancy/apps/agents/internal/usage"
	"github.com/3thanHead/consultancy/packages/go/config"
)

// Database is the service's database on the server in DATABASE_URL, whatever
// database that URL names: each service has its own.
const Database = "agents"

// connectTimeout bounds the first connection: Neon takes a few seconds to
// wake a database that has scaled to zero.
const connectTimeout = 30 * time.Second

// Store is a usage.Store in Postgres.
type Store struct {
	db *pgxpool.Pool
}

var _ usage.Store = (*Store)(nil)

// Open connects to the agents database on the server at url. It fails if
// the database hasn't been migrated. Errors never include the URL, which
// holds the password.
func Open(ctx context.Context, url config.Secret) (*Store, error) {
	return open(ctx, url, Database)
}

func open(ctx context.Context, url config.Secret, database string) (*Store, error) {
	if !url.IsSet() {
		return nil, errors.New("DATABASE_URL is not set")
	}
	cfg, err := pgxpool.ParseConfig(url.Reveal())
	if err != nil {
		return nil, errors.New("DATABASE_URL is not a valid Postgres connection string")
	}
	cfg.ConnConfig.Database = database

	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect to Postgres: %w", err)
	}
	var migrated bool
	// The table the newest migration adds.
	err = db.QueryRow(ctx, `SELECT to_regclass('sessions') IS NOT NULL`).Scan(&migrated)
	var pgErr *pgconn.PgError
	const noSuchDatabase = "3D000"
	if (err == nil && !migrated) || (errors.As(err, &pgErr) && pgErr.Code == noSuchDatabase) {
		db.Close()
		return nil, fmt.Errorf("the %s database is missing migrations: run `make migrate`", database)
	}
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to Postgres: %w", err)
	}
	return &Store{db: db}, nil
}

// Close closes every connection.
func (s *Store) Close() { s.db.Close() }

// Ping checks that the database answers.
func (s *Store) Ping(ctx context.Context) error { return s.db.Ping(ctx) }

// Add implements usage.Store, in one statement, so two calls at once each
// add their tokens.
func (s *Store) Add(ctx context.Context, step usage.Step) (usage.Session, error) {
	var out usage.Session
	err := s.db.QueryRow(ctx, `
		INSERT INTO sessions (id, agent, staff, model, input_tokens, output_tokens, model_calls)
		VALUES ($1, $2, $3, $4, $5, $6, 1)
		ON CONFLICT (id) DO UPDATE SET
			model         = EXCLUDED.model,
			input_tokens  = sessions.input_tokens + EXCLUDED.input_tokens,
			output_tokens = sessions.output_tokens + EXCLUDED.output_tokens,
			model_calls   = sessions.model_calls + 1,
			updated_at    = now()
		WHERE sessions.agent = EXCLUDED.agent AND sessions.staff = EXCLUDED.staff
		RETURNING id, agent, staff, model, input_tokens, output_tokens, model_calls, started_at, updated_at`,
		step.Session, step.Agent, step.Staff, step.Model, step.Tokens.Input, step.Tokens.Output,
	).Scan(&out.ID, &out.Agent, &out.Staff, &out.Model, &out.Tokens.Input, &out.Tokens.Output,
		&out.ModelCalls, &out.Started, &out.Updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return usage.Session{}, usage.ErrOtherAgent
	}
	if err != nil {
		return usage.Session{}, fmt.Errorf("save session %s: %w", step.Session, err)
	}
	return out, nil
}
