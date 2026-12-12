// Package postgres stores workflow runs and their history in PostgreSQL:
// the docker-compose Postgres locally (`make up`), and Neon in the cloud
// (#278). Select it with WORKFLOW_STORE=postgres; memory is the default.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/3thanHead/consultancy/pkg/config"
	"github.com/3thanHead/consultancy/services/workflows/internal/migrate"
	"github.com/3thanHead/consultancy/services/workflows/internal/workflow"
	"github.com/3thanHead/consultancy/services/workflows/migrations"
)

// Schema is the service's Postgres schema: it holds every table the service
// uses (services/workflows/migrations).
const Schema = "workflows"

// ConnectTimeout bounds the first connection. Neon scales an idle database
// to zero, and waking it takes a few seconds at most.
const ConnectTimeout = 30 * time.Second

// Open connects to the database at url and checks that it answers. Errors
// never include the URL, which holds the password.
func Open(ctx context.Context, url config.Secret) (*pgxpool.Pool, error) {
	if !url.IsSet() {
		return nil, errors.New("DATABASE_URL is not set")
	}
	cfg, err := pgxpool.ParseConfig(url.Reveal())
	if err != nil {
		return nil, errors.New("DATABASE_URL is not a valid Postgres connection string")
	}
	ctx, cancel := context.WithTimeout(ctx, ConnectTimeout)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect to Postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to Postgres: %w", err)
	}
	return pool, nil
}

// Store is a workflow.Store in Postgres.
type Store struct {
	db *pgxpool.Pool
}

var _ workflow.Store = (*Store)(nil)

// New returns a store on db. It fails if the database is behind the
// service's migrations (make migrate-workflows), so the service never runs
// on an old schema.
func New(ctx context.Context, db *pgxpool.Pool) (*Store, error) {
	sqlDB := stdlib.OpenDBFromPool(db)
	defer sqlDB.Close()
	if err := migrate.Check(ctx, sqlDB, Schema, migrations.FS); err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

// Migrate runs the migrate command args (see migrate.Usage) on the service's
// schema, and writes what it did to out.
func Migrate(ctx context.Context, db *pgxpool.Pool, args []string, out io.Writer) error {
	sqlDB := stdlib.OpenDBFromPool(db)
	defer sqlDB.Close()
	return migrate.Run(ctx, sqlDB, Schema, migrations.FS, args, out)
}

// Save implements workflow.Store. It replaces the run's row, and adds the
// transitions that aren't stored yet: history is append-only.
func (s *Store) Save(ctx context.Context, r *workflow.Run) error {
	inputs, err := json.Marshal(r.Inputs)
	if err != nil {
		return err
	}
	steps, err := json.Marshal(r.Steps)
	if err != nil {
		return err
	}
	var outputs []byte // NULL until the run succeeds
	if r.Outputs != nil {
		if outputs, err = json.Marshal(r.Outputs); err != nil {
			return err
		}
	}

	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO workflows.workflow_runs (id, workflow, status, actor, inputs, outputs, steps, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (id) DO UPDATE SET
				status = EXCLUDED.status, outputs = EXCLUDED.outputs,
				steps = EXCLUDED.steps, updated_at = EXCLUDED.updated_at`,
			r.ID, r.Workflow, r.Status, r.Actor, inputs, outputs, steps, r.CreatedAt, r.UpdatedAt)
		if err != nil {
			return fmt.Errorf("save run: %w", err)
		}

		var stored int
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM workflows.workflow_transitions WHERE run_id = $1`, r.ID).Scan(&stored); err != nil {
			return fmt.Errorf("count transitions: %w", err)
		}
		if stored > len(r.History) {
			return fmt.Errorf("run %s has %d stored transitions but only %d in memory", r.ID, stored, len(r.History))
		}
		batch := &pgx.Batch{}
		for i, t := range r.History[stored:] {
			batch.Queue(`
				INSERT INTO workflows.workflow_transitions (run_id, seq, step, from_status, to_status, actor, reason, at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
				r.ID, stored+i, t.Step, t.From, t.To, t.Actor, t.Reason, t.At)
		}
		if err := tx.SendBatch(ctx, batch).Close(); err != nil {
			return fmt.Errorf("save transitions: %w", err)
		}
		return nil
	})
}

// Get implements workflow.Store.
func (s *Store) Get(ctx context.Context, id string) (*workflow.Run, error) {
	r := &workflow.Run{ID: id}
	var inputs, outputs, steps []byte
	err := s.db.QueryRow(ctx, `
		SELECT workflow, status, actor, inputs, outputs, steps, created_at, updated_at
		FROM workflows.workflow_runs WHERE id = $1`, id).
		Scan(&r.Workflow, &r.Status, &r.Actor, &inputs, &outputs, &steps, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, workflow.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get run: %w", err)
	}
	if err := json.Unmarshal(inputs, &r.Inputs); err != nil {
		return nil, fmt.Errorf("run %s inputs: %w", id, err)
	}
	if outputs != nil {
		if err := json.Unmarshal(outputs, &r.Outputs); err != nil {
			return nil, fmt.Errorf("run %s outputs: %w", id, err)
		}
	}
	if err := json.Unmarshal(steps, &r.Steps); err != nil {
		return nil, fmt.Errorf("run %s steps: %w", id, err)
	}

	rows, err := s.db.Query(ctx, `
		SELECT step, from_status, to_status, actor, reason, at
		FROM workflows.workflow_transitions WHERE run_id = $1 ORDER BY seq`, id)
	if err != nil {
		return nil, fmt.Errorf("get transitions: %w", err)
	}
	r.History, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (workflow.Transition, error) {
		var t workflow.Transition
		err := row.Scan(&t.Step, &t.From, &t.To, &t.Actor, &t.Reason, &t.At)
		return t, err
	})
	if err != nil {
		return nil, fmt.Errorf("get transitions: %w", err)
	}
	return r, nil
}
