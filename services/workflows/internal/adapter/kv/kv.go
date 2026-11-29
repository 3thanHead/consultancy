// Package kv is the key-value adapter. Locally it keeps values in memory;
// a Redis backend (KV_BACKEND=redis) comes with #273.
package kv

import (
	"context"
	"strconv"
	"sync"

	"github.com/3thanHead/consultancy/services/workflows/internal/adapter"
)

// Store is a key-value backend.
type Store interface {
	Put(ctx context.Context, key, value string) error
	Get(ctx context.Context, key string) (value string, found bool, err error)
}

// Adapter returns the kv adapter, backed by s.
func Adapter(s Store) adapter.Adapter {
	key := adapter.Input{Description: "The key.", Required: true}
	return adapter.Adapter{
		Name: "kv",
		Actions: map[string]adapter.Action{
			"put": {
				Description: "Stores value at key, replacing any value already there.",
				Inputs: map[string]adapter.Input{
					"key":   key,
					"value": {Description: "The value to store.", Required: true},
				},
				Outputs: []string{"key"},
				Run: func(ctx context.Context, in map[string]string) (map[string]string, error) {
					if err := s.Put(ctx, in["key"], in["value"]); err != nil {
						return nil, err
					}
					return map[string]string{"key": in["key"]}, nil
				},
			},
			"get": {
				Description: `Reads the value at key. found is "true" or "false"; value is "" when not found.`,
				Inputs:      map[string]adapter.Input{"key": key},
				Outputs:     []string{"value", "found"},
				Run: func(ctx context.Context, in map[string]string) (map[string]string, error) {
					v, ok, err := s.Get(ctx, in["key"])
					if err != nil {
						return nil, err
					}
					return map[string]string{"value": v, "found": strconv.FormatBool(ok)}, nil
				},
			},
		},
	}
}

// Memory is an in-memory Store, the local default. Values are lost when the
// service stops.
type Memory struct {
	mu     sync.RWMutex
	values map[string]string
}

// NewMemory returns an empty in-memory store.
func NewMemory() *Memory { return &Memory{values: map[string]string{}} }

// Put implements Store.
func (m *Memory) Put(_ context.Context, key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.values[key] = value
	return nil
}

// Get implements Store.
func (m *Memory) Get(_ context.Context, key string) (string, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.values[key]
	return v, ok, nil
}
