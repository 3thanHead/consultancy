// Package usagetest is the test every usage.Store passes: in memory and in
// Postgres.
package usagetest

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/3thanHead/consultancy/apps/agents/internal/usage"
)

// TestStore runs the Store tests on stores newStore makes, one per test.
func TestStore(t *testing.T, newStore func(t *testing.T) usage.Store) {
	ctx := context.Background()
	step := func(session string, in, out int64) usage.Step {
		return usage.Step{Session: session, Agent: "hello", Staff: "ada@example.com", Model: "fake", Tokens: usage.Tokens{Input: in, Output: out}}
	}

	t.Run("adds each step to its session's total", func(t *testing.T) {
		s := newStore(t)
		if _, err := s.Add(ctx, step("session-aaaa", 100, 20)); err != nil {
			t.Fatal(err)
		}
		second := step("session-aaaa", 50, 5)
		second.Model = "ollama/gpt-oss-agents"
		got, err := s.Add(ctx, second)
		if err != nil {
			t.Fatal(err)
		}
		want := usage.Tokens{Input: 150, Output: 25}
		if got.ID != "session-aaaa" || got.Agent != "hello" || got.Staff != "ada@example.com" ||
			got.Tokens != want || got.ModelCalls != 2 || got.Model != "ollama/gpt-oss-agents" {
			t.Errorf("Add = %+v, want 150 in, 25 out, 2 calls, the last model", got)
		}
		if got.Started.IsZero() || got.Updated.Before(got.Started) {
			t.Errorf("Started %v, Updated %v: want both set, in order", got.Started, got.Updated)
		}
	})

	t.Run("keeps sessions apart", func(t *testing.T) {
		s := newStore(t)
		if _, err := s.Add(ctx, step("session-aaaa", 100, 20)); err != nil {
			t.Fatal(err)
		}
		got, err := s.Add(ctx, step("session-bbbb", 7, 3))
		if err != nil {
			t.Fatal(err)
		}
		if got.Tokens != (usage.Tokens{Input: 7, Output: 3}) || got.ModelCalls != 1 {
			t.Errorf("a new session = %+v, want only its own step", got)
		}
	})

	t.Run("refuses a session of another agent or person", func(t *testing.T) {
		s := newStore(t)
		if _, err := s.Add(ctx, step("session-aaaa", 1, 1)); err != nil {
			t.Fatal(err)
		}
		other := step("session-aaaa", 1, 1)
		other.Agent = "leads"
		if _, err := s.Add(ctx, other); !errors.Is(err, usage.ErrOtherAgent) {
			t.Errorf("another agent: err = %v, want ErrOtherAgent", err)
		}
		other = step("session-aaaa", 1, 1)
		other.Staff = "eve@example.com"
		if _, err := s.Add(ctx, other); !errors.Is(err, usage.ErrOtherAgent) {
			t.Errorf("another person: err = %v, want ErrOtherAgent", err)
		}
	})

	t.Run("adds steps made at the same time", func(t *testing.T) {
		s := newStore(t)
		var wg sync.WaitGroup
		for range 10 {
			wg.Go(func() {
				if _, err := s.Add(ctx, step("session-cccc", 10, 1)); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		got, err := s.Add(ctx, step("session-cccc", 0, 0))
		if err != nil {
			t.Fatal(err)
		}
		if got.Tokens != (usage.Tokens{Input: 100, Output: 10}) || got.ModelCalls != 11 {
			t.Errorf("after 10 steps at once = %+v, want 100 in, 10 out, 11 calls", got)
		}
	})
}
