// Package usage is the agents' token profiler. It counts the tokens every
// model call uses, whichever model runs (Count), adds them to the session
// the run belongs to, saves the session's running total after every call
// (Store), and estimates what the same tokens would cost on hosted models
// (HostedPrices), so a run on a free local model shows what it would cost
// in production.
package usage

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Tokens is a count of input (prompt) and output tokens. Output includes
// any thinking: providers bill it as output.
type Tokens struct {
	Input  int64 `json:"input_tokens"`
	Output int64 `json:"output_tokens"`
}

// Total is input and output together.
func (t Tokens) Total() int64 { return t.Input + t.Output }

// Session is what one session has used so far. A session is a thread in
// the agents chat app: every run in it, until staff start a new thread.
type Session struct {
	ID    string
	Agent string
	// Staff is who ran it, as the gateway says (X-Staff-Email); empty when
	// the service is called directly.
	Staff string
	// Model is the AGENTS_MODEL setting of the last call, such as
	// "ollama/gpt-oss-agents".
	Model      string
	Tokens     Tokens
	ModelCalls int64
	Started    time.Time
	Updated    time.Time
}

// Step is one model call's tokens, for a session.
type Step struct {
	Session string
	Agent   string
	Staff   string
	Model   string
	Tokens  Tokens
}

// ErrOtherAgent means a step names a session that belongs to another agent
// or another person: a session id is never shared between them.
var ErrOtherAgent = errors.New("the session belongs to another agent or person")

// Store keeps each session's running total.
type Store interface {
	// Add adds a step to its session, creating the session on its first
	// step, and returns the session's new total.
	Add(ctx context.Context, step Step) (Session, error)
}

// MaxMemorySessions caps a MemoryStore: every run without a session is a
// session of its own, so a long-lived service would otherwise keep growing.
const MaxMemorySessions = 10_000

// MemoryStore is a Store in memory, lost on restart: the local default. When
// it's full, a new session replaces the one least recently used.
type MemoryStore struct {
	mu       sync.Mutex
	sessions map[string]Session
	max      int
	now      func() time.Time
}

// NewMemoryStore returns an empty MemoryStore of MaxMemorySessions.
func NewMemoryStore() *MemoryStore { return newMemoryStore(MaxMemorySessions) }

func newMemoryStore(max int) *MemoryStore {
	return &MemoryStore{sessions: map[string]Session{}, max: max, now: time.Now}
}

var _ Store = (*MemoryStore)(nil)

// Add implements Store.
func (m *MemoryStore) Add(_ context.Context, step Step) (Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	s, ok := m.sessions[step.Session]
	if !ok {
		if len(m.sessions) >= m.max {
			m.evictOldest()
		}
		s = Session{ID: step.Session, Agent: step.Agent, Staff: step.Staff, Started: now}
	} else if s.Agent != step.Agent || s.Staff != step.Staff {
		return Session{}, ErrOtherAgent
	}
	s.Model = step.Model
	s.Tokens.Input += step.Tokens.Input
	s.Tokens.Output += step.Tokens.Output
	s.ModelCalls++
	s.Updated = now
	m.sessions[step.Session] = s
	return s, nil
}

// evictOldest drops the session least recently used.
func (m *MemoryStore) evictOldest() {
	var oldest string
	var at time.Time
	for id, s := range m.sessions {
		if oldest == "" || s.Updated.Before(at) {
			oldest, at = id, s.Updated
		}
	}
	delete(m.sessions, oldest)
}
