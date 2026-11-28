// Command workflows runs the workflows service. It runs workflows defined in
// YAML (services/workflows/templates): each declares its inputs and outputs
// and runs a series of steps, which call actions from Go adapters.
package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/3thanHead/consultancy/pkg/config"
	"github.com/3thanHead/consultancy/pkg/logging"
	"github.com/3thanHead/consultancy/pkg/server"
	"github.com/3thanHead/consultancy/services/workflows/internal/adapter"
	"github.com/3thanHead/consultancy/services/workflows/internal/adapter/kv"
	"github.com/3thanHead/consultancy/services/workflows/internal/adapter/text"
	"github.com/3thanHead/consultancy/services/workflows/internal/httpapi"
	"github.com/3thanHead/consultancy/services/workflows/internal/workflow"
	"github.com/3thanHead/consultancy/services/workflows/templates"
)

func main() {
	cfg := config.Load("workflows", 8081)
	log := logging.New(cfg)

	engine, err := newEngine(log)
	if err != nil {
		log.Error("workflows didn't load", "err", err)
		os.Exit(1)
	}
	log.Info("workflows loaded", "count", len(engine.Definitions()))

	if err := server.Run(cfg, log, httpapi.NewRouter(engine, log)); err != nil {
		log.Error("server exited", "err", err)
		os.Exit(1)
	}
}

// newEngine registers the adapters and loads the templates. Each adapter's
// backend is local for now; the env vars that pick a cloud backend come with
// their adapters (#272, #273, #274).
func newEngine(log *slog.Logger) (*workflow.Engine, error) {
	reg, err := adapter.NewRegistry(
		text.Adapter(),
		kv.Adapter(kv.NewMemory()),
	)
	if err != nil {
		return nil, fmt.Errorf("adapters: %w", err)
	}
	defs, err := workflow.Load(templates.FS, reg)
	if err != nil {
		return nil, fmt.Errorf("templates: %w", err)
	}
	return workflow.NewEngine(defs, reg, workflow.NewMemoryStore(), log), nil
}
