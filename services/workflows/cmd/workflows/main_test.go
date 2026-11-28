package main

import (
	"context"
	"testing"

	"github.com/3thanHead/consultancy/pkg/config"
	"github.com/3thanHead/consultancy/services/workflows/internal/workflow"
)

func TestNewStore(t *testing.T) {
	ctx := context.Background()

	s, closeStore, err := newStore(ctx, config.Config{}, "memory")
	if err != nil {
		t.Fatal(err)
	}
	closeStore()
	if _, ok := s.(*workflow.MemoryStore); !ok {
		t.Errorf("memory gave a %T", s)
	}

	if _, _, err := newStore(ctx, config.Config{}, "postgres"); err == nil {
		t.Error("postgres with no DATABASE_URL succeeded")
	}
	if _, _, err := newStore(ctx, config.Config{}, "redis"); err == nil {
		t.Error("an unknown store succeeded")
	}
}
