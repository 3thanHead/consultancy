package main

import (
	"context"
	"testing"

	"github.com/3thanHead/consultancy/apps/lead/internal/lead"
	"github.com/3thanHead/consultancy/packages/go/config"
)

func TestNewStore(t *testing.T) {
	ctx := context.Background()
	s, closeStore, ready, err := newStore(ctx, config.Config{}, "memory")
	if err != nil {
		t.Fatal(err)
	}
	closeStore()
	if _, ok := s.(*lead.MemoryStore); !ok || len(ready) != 0 {
		t.Errorf("memory gave a %T with %d readiness checks", s, len(ready))
	}
	for _, kind := range []string{"postgres", "redis"} { // postgres with no DATABASE_URL
		if _, _, _, err := newStore(ctx, config.Config{}, kind); err == nil {
			t.Errorf("%s succeeded", kind)
		}
	}
}
