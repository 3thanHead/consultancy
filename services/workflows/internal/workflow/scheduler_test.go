package workflow

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/3thanHead/consultancy/services/workflows/internal/adapter"
)

// fakeClock drives a Scheduler: each time the scheduler waits, the test
// gets the wait and decides when it ends.
type fakeClock struct {
	mu    sync.Mutex
	now   time.Time
	waits chan chan time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) After(time.Duration) <-chan time.Time {
	ch := make(chan time.Time, 1)
	c.waits <- ch
	return ch
}

// tick waits for the scheduler to wait, moves the clock to t and wakes it.
func (c *fakeClock) tick(t *testing.T, to time.Time) {
	t.Helper()
	var ch chan time.Time
	select {
	case ch = <-c.waits:
	case <-time.After(5 * time.Second):
		t.Fatal("the scheduler isn't waiting")
	}
	c.mu.Lock()
	c.now = to
	c.mu.Unlock()
	ch <- to
}

// recordingStore remembers the ids of the runs saved to it.
type recordingStore struct {
	*MemoryStore
	mu  sync.Mutex
	ids []string
}

func (s *recordingStore) Save(ctx context.Context, r *Run) error {
	s.mu.Lock()
	if len(r.History) == 1 {
		s.ids = append(s.ids, r.ID)
	}
	s.mu.Unlock()
	return s.MemoryStore.Save(ctx, r)
}

func (s *recordingStore) runs(t *testing.T) []*Run {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	var runs []*Run
	for _, id := range s.ids {
		r, err := s.Get(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		runs = append(runs, r)
	}
	return runs
}

// newScheduled returns a scheduler for one workflow whose step reports each
// call on started, then waits for release (or for the run to be cancelled).
func newScheduled(t *testing.T, src string) (*Scheduler, *fakeClock, *recordingStore, chan string, chan struct{}) {
	t.Helper()
	started, release := make(chan string, 10), make(chan struct{})
	reg, err := adapter.NewRegistry(adapter.Adapter{Name: "test", Actions: map[string]adapter.Action{
		"wait": {
			Inputs:  map[string]adapter.Input{"value": {}},
			Outputs: []string{"value"},
			Run: func(ctx context.Context, in map[string]string) (map[string]string, error) {
				started <- in["value"]
				select {
				case <-release:
					return map[string]string{"value": in["value"]}, nil
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	d := mustParse(t, reg, src)
	store := &recordingStore{MemoryStore: NewMemoryStore()}
	s := NewScheduler(NewEngine(map[string]*Definition{d.Name: d}, reg, store, discard()), discard())
	clock := &fakeClock{now: at("2026-11-30 08:59").Add(30 * time.Second), waits: make(chan chan time.Time)}
	s.now, s.after = clock.Now, clock.After
	return s, clock, store, started, release
}

const scheduled = `
name: nightly
inputs:
  who: {required: true}
steps:
  - {id: one, uses: test/wait, with: {value: "${{ inputs.who }}"}}
schedule:
  - cron: "0 9 * * *"
    inputs: {who: morning}
  - cron: "*/30 * * * *"
    inputs: {who: half-hour}
`

func expectStarted(t *testing.T, started chan string, want string) {
	t.Helper()
	select {
	case got := <-started:
		if got != want {
			t.Errorf("started with %q, want %q", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("no run started; want one with %q", want)
	}
}

func expectNothingStarted(t *testing.T, started chan string) {
	t.Helper()
	select {
	case got := <-started:
		t.Errorf("a run started with %q; want none", got)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestSchedulerStartsDueRuns(t *testing.T) {
	s, clock, store, started, release := newScheduled(t, scheduled)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()

	clock.tick(t, at("2026-11-30 09:00")) // both entries match 09:00
	got := map[string]bool{}
	for range 2 {
		select {
		case v := <-started:
			got[v] = true
		case <-time.After(5 * time.Second):
			t.Fatal("want two runs at 09:00")
		}
	}
	if !got["morning"] || !got["half-hour"] {
		t.Errorf("started %v, want morning and half-hour", got)
	}
	release <- struct{}{}
	release <- struct{}{}

	clock.tick(t, at("2026-11-30 09:01"))
	expectNothingStarted(t, started)

	clock.tick(t, at("2026-11-30 09:30"))
	expectStarted(t, started, "half-hour")
	release <- struct{}{}

	<-clock.waits // wait for the scheduler to wait again...
	cancel()      // ...then stop it
	<-done
	runs := store.runs(t)
	if len(runs) != 3 {
		t.Fatalf("%d runs, want 3", len(runs))
	}
	for _, r := range runs {
		if r.Status != Succeeded || r.Actor != Scheduled {
			t.Errorf("run %s: status %s, actor %s; want succeeded by %s", r.ID, r.Status, r.Actor, Scheduled)
		}
	}
}

func TestSchedulerDoesNotOverlapRuns(t *testing.T) {
	s, clock, store, started, release := newScheduled(t, `
name: slow
steps:
  - {id: one, uses: test/wait, with: {value: x}}
schedule:
  - cron: "* * * * *"
`)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()

	clock.tick(t, at("2026-11-30 09:00"))
	expectStarted(t, started, "x")
	clock.tick(t, at("2026-11-30 09:01")) // still running: skipped
	expectNothingStarted(t, started)
	release <- struct{}{}
	waitFor(t, func() bool { r := store.runs(t); return len(r) == 1 && r[0].Status == Succeeded })
	clock.tick(t, at("2026-11-30 09:02"))
	expectStarted(t, started, "x")
	release <- struct{}{}

	<-clock.waits
	cancel()
	<-done
	if n := len(store.runs(t)); n != 2 {
		t.Errorf("%d runs, want 2", n)
	}
}

func TestSchedulerShutdownCancelsRuns(t *testing.T) {
	s, clock, store, started, _ := newScheduled(t, scheduled)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()

	clock.tick(t, at("2026-11-30 09:30"))
	expectStarted(t, started, "half-hour")
	<-clock.waits
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run didn't return after its context was cancelled")
	}
	// Run waited for the run, so it's already recorded.
	if runs := store.runs(t); len(runs) != 1 || runs[0].Status != Cancelled {
		t.Errorf("runs = %+v, want one cancelled", runs)
	}
}

func TestSchedulerIgnoresClockGoingBack(t *testing.T) {
	s, clock, _, started, release := newScheduled(t, scheduled)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Run(ctx)

	clock.tick(t, at("2026-11-30 09:30"))
	expectStarted(t, started, "half-hour")
	release <- struct{}{}
	clock.tick(t, at("2026-11-30 09:29")) // the clock is set back...
	clock.tick(t, at("2026-11-30 09:30")) // ...and reaches 09:30 again
	expectNothingStarted(t, started)
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for range 500 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out")
}
