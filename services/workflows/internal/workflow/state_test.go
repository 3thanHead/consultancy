package workflow

import (
	"errors"
	"testing"
	"time"
)

func TestRunTransitions(t *testing.T) {
	d := &Definition{Name: "x", Steps: []Step{{ID: "a"}, {ID: "b"}}}
	at := time.Unix(0, 0)

	allowed := [][]Status{
		{Running, Succeeded},
		{Running, Failed},
		{Running, Cancelled},
		{Cancelled},
	}
	for _, path := range allowed {
		r := newRun("r", d, nil, "me", at)
		for _, to := range path {
			if err := r.moveTo(to, "me", "test", at); err != nil {
				t.Errorf("path %v: %v", path, err)
			}
		}
	}

	rejected := [][]Status{
		{Succeeded},        // pending → succeeded skips running
		{Running, Pending}, // no going back
		{Running, Succeeded, Running},
		{Cancelled, Running}, // terminal
	}
	for _, path := range rejected {
		r := newRun("r", d, nil, "me", at)
		var err error
		for _, to := range path {
			if err = r.moveTo(to, "me", "test", at); err != nil {
				break
			}
		}
		if !errors.Is(err, ErrInvalidTransition) {
			t.Errorf("path %v: err = %v, want ErrInvalidTransition", path, err)
		}
	}
}

func TestStepTransitions(t *testing.T) {
	d := &Definition{Name: "x", Steps: []Step{{ID: "a"}}}
	at := time.Unix(0, 0)
	for _, c := range []struct {
		path []Status
		ok   bool
	}{
		{[]Status{Running, Succeeded}, true},
		{[]Status{Running, Failed}, true},
		{[]Status{Skipped}, true},
		{[]Status{Succeeded}, false},
		{[]Status{Running, Skipped}, false},
		{[]Status{Skipped, Running}, false},
	} {
		r := newRun("r", d, nil, "me", at)
		var err error
		for _, to := range c.path {
			if err = r.moveStep(0, to, "me", "test", at); err != nil {
				break
			}
		}
		if (err == nil) != c.ok {
			t.Errorf("path %v: err = %v, want ok=%v", c.path, err, c.ok)
		}
	}
}

func TestTransitionsAreRecorded(t *testing.T) {
	d := &Definition{Name: "x", Steps: []Step{{ID: "a"}}}
	at := time.Unix(100, 0)
	r := newRun("r", d, nil, "alice", at)
	_ = r.moveTo(Running, "alice", "started", at)
	_ = r.moveStep(0, Running, System, "started", at)

	want := []Transition{
		{To: Pending, Actor: "alice", Reason: "created", At: at},
		{From: Pending, To: Running, Actor: "alice", Reason: "started", At: at},
		{Step: "a", From: Pending, To: Running, Actor: System, Reason: "started", At: at},
	}
	if len(r.History) != len(want) {
		t.Fatalf("history = %+v", r.History)
	}
	for i := range want {
		if r.History[i] != want[i] {
			t.Errorf("history[%d] = %+v, want %+v", i, r.History[i], want[i])
		}
	}
	// A rejected move isn't recorded.
	_ = r.moveTo(Pending, "alice", "back", at)
	if len(r.History) != len(want) {
		t.Errorf("a rejected transition was recorded: %+v", r.History[len(r.History)-1])
	}
}
