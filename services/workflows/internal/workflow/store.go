package workflow

import (
	"context"
	"errors"
	"sync"
)

// ErrNotFound is returned for a run that doesn't exist.
var ErrNotFound = errors.New("not found")

// Store keeps runs and their history. The local default is memory; Postgres
// comes with #272.
type Store interface {
	// Save creates or replaces the run.
	Save(ctx context.Context, r *Run) error
	// Get returns the run, or ErrNotFound.
	Get(ctx context.Context, id string) (*Run, error)
}

// MemoryStore is an in-memory Store. Runs are lost when the service stops.
type MemoryStore struct {
	mu   sync.RWMutex
	runs map[string]*Run
}

// NewMemoryStore returns an empty in-memory store.
func NewMemoryStore() *MemoryStore { return &MemoryStore{runs: map[string]*Run{}} }

// Save implements Store.
func (m *MemoryStore) Save(_ context.Context, r *Run) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.runs[r.ID] = r.clone()
	return nil
}

// Get implements Store.
func (m *MemoryStore) Get(_ context.Context, id string) (*Run, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.runs[id]
	if !ok {
		return nil, ErrNotFound
	}
	return r.clone(), nil
}
