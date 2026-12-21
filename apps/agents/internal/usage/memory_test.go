package usage

import (
	"context"
	"testing"
	"time"
)

func TestMemoryStoreDropsTheLeastRecentlyUsedSessionWhenFull(t *testing.T) {
	ctx := context.Background()
	m := newMemoryStore(2)
	clock := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	m.now = func() time.Time { clock = clock.Add(time.Second); return clock }
	add := func(id string) Session {
		t.Helper()
		s, err := m.Add(ctx, Step{Session: id, Agent: "hello", Tokens: Tokens{Input: 1}})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	add("session-aaaa")
	add("session-bbbb")
	add("session-aaaa") // used again: bbbb is now the oldest
	add("session-cccc")
	if len(m.sessions) != 2 {
		t.Fatalf("%d sessions kept, want 2", len(m.sessions))
	}
	if _, ok := m.sessions["session-bbbb"]; ok {
		t.Error("kept session-bbbb, the least recently used")
	}
	if got := add("session-aaaa"); got.ModelCalls != 3 {
		t.Errorf("session-aaaa = %+v, want its 3 calls kept", got)
	}
}
