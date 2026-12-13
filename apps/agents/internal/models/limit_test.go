package models

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/adk/model"
)

func TestLimitPerMinute(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, pacific)
	l := Limit(Fake{}, 2, 0)
	l.now = func() time.Time { return now }
	for i := 0; i < 2; i++ {
		if wait, err := l.try(); wait != 0 || err != nil {
			t.Fatalf("call %d: wait %v, err %v", i, wait, err)
		}
	}
	wait, err := l.try()
	if err != nil || wait <= 0 || wait > time.Minute+time.Millisecond {
		t.Fatalf("third call in a minute: wait %v, err %v; want a wait of up to a minute", wait, err)
	}
	now = now.Add(time.Minute + time.Second)
	if wait, err := l.try(); wait != 0 || err != nil {
		t.Errorf("a minute later: wait %v, err %v", wait, err)
	}
}

func TestLimitPerDayResetsAtPacificMidnight(t *testing.T) {
	now := time.Date(2026, 12, 13, 23, 59, 0, 0, pacific)
	l := Limit(Fake{}, 0, 1)
	l.now = func() time.Time { return now }
	if _, err := l.try(); err != nil {
		t.Fatal(err)
	}
	if _, err := l.try(); !errors.Is(err, ErrDailyCap) {
		t.Fatalf("second call today: got %v, want ErrDailyCap", err)
	}
	now = now.Add(2 * time.Minute) // past midnight Pacific
	if _, err := l.try(); err != nil {
		t.Errorf("after midnight Pacific: got %v", err)
	}
}

func TestLimitedReturnsTheCapAsTheModelsError(t *testing.T) {
	l := Limit(Fake{}, 0, 1)
	call := func() error {
		for _, err := range l.GenerateContent(context.Background(), &model.LLMRequest{}, false) {
			return err
		}
		return nil
	}
	if err := call(); err != nil {
		t.Fatal(err)
	}
	if err := call(); !errors.Is(err, ErrDailyCap) {
		t.Errorf("got %v, want ErrDailyCap", err)
	}
}

func TestLimitedWaitStopsWithTheContext(t *testing.T) {
	l := Limit(Fake{}, 1, 0)
	if err := l.acquire(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := l.acquire(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v, want the context's deadline", err)
	}
}
