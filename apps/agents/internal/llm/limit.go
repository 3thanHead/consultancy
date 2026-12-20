package llm

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"sync"
	"time"

	"google.golang.org/adk/model"
)

// ErrDailyCap means the model's requests for today are used up.
var ErrDailyCap = errors.New("the daily model request cap is reached")

// pacific is where the daily cap resets, at midnight (it matched Gemini's
// free tier, which the agents used before).
var pacific = mustLoad("America/Los_Angeles")

// Limited caps how often a model is called: per minute (a call waits for a
// free slot) and per day (a call fails with ErrDailyCap). Set the caps below
// the project's limits in AI Studio. The counts are per instance and start
// again on restart; caps shared across instances come with #521.
type Limited struct {
	next      model.LLM
	perMinute int
	perDay    int
	now       func() time.Time

	mu     sync.Mutex
	recent []time.Time // calls in the last minute
	day    string      // the Pacific date of dayN
	dayN   int
}

// Limit wraps m with caps. A cap of 0 or less means no cap.
func Limit(m model.LLM, perMinute, perDay int) *Limited {
	return &Limited{next: m, perMinute: perMinute, perDay: perDay, now: time.Now}
}

// Name implements model.LLM.
func (l *Limited) Name() string { return l.next.Name() }

// GenerateContent implements model.LLM.
func (l *Limited) GenerateContent(ctx context.Context, req *model.LLMRequest, stream bool) iter.Seq2[*model.LLMResponse, error] {
	if err := l.acquire(ctx); err != nil {
		return func(yield func(*model.LLMResponse, error) bool) { yield(nil, err) }
	}
	return l.next.GenerateContent(ctx, req, stream)
}

func (l *Limited) acquire(ctx context.Context) error {
	for {
		wait, err := l.try()
		if err != nil || wait == 0 {
			return err
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return fmt.Errorf("waiting for a model request slot: %w", ctx.Err())
		case <-t.C:
		}
	}
}

// try takes a slot, or says how long to wait for one.
func (l *Limited) try() (time.Duration, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if today := now.In(pacific).Format(time.DateOnly); today != l.day {
		l.day, l.dayN = today, 0
	}
	if l.perDay > 0 && l.dayN >= l.perDay {
		return 0, ErrDailyCap
	}
	if l.perMinute > 0 {
		cutoff := now.Add(-time.Minute)
		kept := l.recent[:0]
		for _, t := range l.recent {
			if t.After(cutoff) {
				kept = append(kept, t)
			}
		}
		l.recent = kept
		if len(l.recent) >= l.perMinute {
			return l.recent[0].Sub(cutoff) + time.Millisecond, nil
		}
		l.recent = append(l.recent, now)
	}
	l.dayN++
	return 0, nil
}

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}
