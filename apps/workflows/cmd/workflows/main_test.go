package main

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/3thanHead/consultancy/apps/workflows/internal/workflow"
	"github.com/3thanHead/consultancy/packages/go/config"
)

func TestNewStore(t *testing.T) {
	ctx := context.Background()

	s, closeStore, ready, err := newStore(ctx, config.Config{}, "memory")
	if err != nil {
		t.Fatal(err)
	}
	closeStore()
	if len(ready) != 0 {
		t.Error("the memory store has readiness checks")
	}
	if _, ok := s.(*workflow.MemoryStore); !ok {
		t.Errorf("memory gave a %T", s)
	}

	if _, _, _, err := newStore(ctx, config.Config{}, "postgres"); err == nil {
		t.Error("postgres with no DATABASE_URL succeeded")
	}
	if _, _, _, err := newStore(ctx, config.Config{}, "redis"); err == nil {
		t.Error("an unknown store succeeded")
	}
}

func TestStartScheduler(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	engine, err := newEngine(log, workflow.NewMemoryStore(), config.Secret{}, "http://localhost:8082")
	if err != nil {
		t.Fatal(err)
	}
	for _, setting := range []string{"on", "off"} {
		stop, err := startScheduler(engine, log, setting)
		if err != nil {
			t.Fatalf("%s: %v", setting, err)
		}
		stop() // returns once the scheduler has stopped
	}
	if _, err := startScheduler(engine, log, "yes"); err == nil {
		t.Error("an unknown WORKFLOW_SCHEDULE value was accepted")
	}
}
