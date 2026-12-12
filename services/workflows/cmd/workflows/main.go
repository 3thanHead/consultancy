// Command workflows runs the workflows service. It runs workflows defined in
// YAML (services/workflows/templates): each declares its inputs and outputs
// and runs a series of steps, which call actions from Go adapters, call Go
// scripts or run Bash scripts. A workflow with a schedule also runs on its
// own.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/3thanHead/consultancy/pkg/config"
	"github.com/3thanHead/consultancy/pkg/logging"
	"github.com/3thanHead/consultancy/pkg/server"
	"github.com/3thanHead/consultancy/services/workflows/internal/adapter"
	"github.com/3thanHead/consultancy/services/workflows/internal/adapter/database"
	"github.com/3thanHead/consultancy/services/workflows/internal/adapter/kv"
	"github.com/3thanHead/consultancy/services/workflows/internal/adapter/text"
	"github.com/3thanHead/consultancy/services/workflows/internal/httpapi"
	"github.com/3thanHead/consultancy/services/workflows/internal/workflow"
	"github.com/3thanHead/consultancy/services/workflows/internal/workflow/postgres"
	"github.com/3thanHead/consultancy/services/workflows/scripts"
	"github.com/3thanHead/consultancy/services/workflows/templates"
)

func main() {
	cfg := config.Load("workflows", 8081)
	log := logging.New(cfg)
	// `workflows migrate [up|down|status]` migrates DATABASE_URL and exits
	// (make migrate-workflows); the deploy runs it before a new revision.
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		if err := runMigrate(cfg, os.Args[2:]); err != nil {
			log.Error("migrate failed", "err", err)
			os.Exit(1)
		}
		return
	}
	if err := run(cfg, log); err != nil {
		log.Error("workflows stopped", "err", err)
		os.Exit(1)
	}
}

func runMigrate(cfg config.Config, args []string) error {
	ctx := context.Background()
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	return postgres.Migrate(ctx, db, args, os.Stdout)
}

func run(cfg config.Config, log *slog.Logger) error {
	store, closeStore, ready, err := newStore(context.Background(), cfg, config.String("WORKFLOW_STORE", "memory"))
	if err != nil {
		return fmt.Errorf("run store: %w", err)
	}
	defer closeStore()

	engine, err := newEngine(log, store, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("workflows didn't load: %w", err)
	}
	log.Info("workflows loaded", "count", len(engine.Definitions()))

	// Deferred after closeStore, so it runs first: the scheduler's runs
	// finish saving before the store closes.
	stopScheduler, err := startScheduler(engine, log, config.String("WORKFLOW_SCHEDULE", "on"))
	if err != nil {
		return err
	}
	defer stopScheduler()

	return server.Run(cfg, log, httpapi.NewRouter(engine, log), ready...)
}

// startScheduler starts the scheduler unless schedule is "off", and returns
// a function that stops it and waits for its runs. It's on by default,
// which suits a local process. In the cloud, where Cloud Run scales to zero,
// Cloud Scheduler will start the runs instead (#29), and Terraform will set
// it to "off".
func startScheduler(engine *workflow.Engine, log *slog.Logger, schedule string) (func(), error) {
	switch schedule {
	case "off":
		return func() {}, nil
	case "on":
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			workflow.NewScheduler(engine, log).Run(ctx)
			close(done)
		}()
		return func() { cancel(); <-done }, nil
	}
	return nil, fmt.Errorf(`WORKFLOW_SCHEDULE is %q: use "on" or "off"`, schedule)
}

// newStore returns the run store that kind names: "memory" (the default) or
// "postgres", which connects to DATABASE_URL. With postgres, it also returns
// a /readyz check that pings the database.
func newStore(ctx context.Context, cfg config.Config, kind string) (workflow.Store, func(), []server.Check, error) {
	switch kind {
	case "memory":
		return workflow.NewMemoryStore(), func() {}, nil, nil
	case "postgres":
		db, err := postgres.Open(ctx, cfg.DatabaseURL)
		if err != nil {
			return nil, nil, nil, err
		}
		s, err := postgres.New(ctx, db)
		if err != nil {
			db.Close()
			return nil, nil, nil, err
		}
		return s, db.Close, []server.Check{db.Ping}, nil
	}
	return nil, nil, nil, fmt.Errorf(`WORKFLOW_STORE is %q: use "memory" or "postgres"`, kind)
}

// newEngine registers the adapters and loads the templates. Each adapter's
// backend is local for now; the env vars that pick a cloud backend come with
// their adapters (#273, #274).
func newEngine(log *slog.Logger, store workflow.Store, databaseURL config.Secret) (*workflow.Engine, error) {
	reg, err := adapter.NewRegistry(
		text.Adapter(),
		kv.Adapter(kv.NewMemory()),
		database.Adapter(databaseURL),
		scripts.Adapter(),
	)
	if err != nil {
		return nil, fmt.Errorf("adapters: %w", err)
	}
	defs, err := workflow.Load(templates.FS, reg)
	if err != nil {
		return nil, fmt.Errorf("templates: %w", err)
	}
	return workflow.NewEngine(defs, reg, store, log), nil
}
