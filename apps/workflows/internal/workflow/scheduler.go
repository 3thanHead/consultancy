package workflow

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// Scheduled is the actor of runs a schedule starts.
const Scheduled = "schedule"

// Scheduler starts workflows at the times their schedule entries name. It
// runs inside the service, which suits a single local process. In the
// cloud, where Cloud Run scales to zero, Cloud Scheduler will call the run
// endpoint instead (#29), and the service runs with WORKFLOW_SCHEDULE=off.
type Scheduler struct {
	engine *Engine
	log    *slog.Logger
	now    func() time.Time
	after  func(time.Duration) <-chan time.Time

	mu      sync.Mutex
	running map[string]bool // schedule entries with a run in progress
	wg      sync.WaitGroup
}

// NewScheduler returns a scheduler for the engine's workflows.
func NewScheduler(e *Engine, log *slog.Logger) *Scheduler {
	return &Scheduler{engine: e, log: log, now: time.Now, after: time.After, running: map[string]bool{}}
}

// Run starts the scheduled workflows due each minute until ctx is done. Then
// it waits for the runs it started, which ctx cancels, so they're recorded
// as cancelled.
func (s *Scheduler) Run(ctx context.Context) {
	defer s.wg.Wait()
	for _, d := range s.engine.Definitions() {
		for _, sc := range d.Schedule {
			s.log.Info("workflow scheduled", "workflow", d.Name, "cron", sc.Cron)
		}
	}
	var last time.Time // the last minute whose runs were started
	for {
		now := s.now()
		next := now.Truncate(time.Minute).Add(time.Minute)
		var woke time.Time
		select {
		case <-ctx.Done():
			return
		case woke = <-s.after(next.Sub(now)):
		}
		// The minute it woke in: normally next, or a later one if the
		// process was paused. If the clock went back, a minute already
		// handled is skipped rather than started twice.
		if minute := woke.Truncate(time.Minute); minute.After(last) {
			s.startDue(ctx, minute)
			last = minute
		}
	}
}

// startDue starts each schedule entry that matches the minute t, unless the
// entry's previous run is still going.
func (s *Scheduler) startDue(ctx context.Context, t time.Time) {
	for _, d := range s.engine.Definitions() {
		for i, sc := range d.Schedule {
			if !sc.cron.matches(t) {
				continue
			}
			key := fmt.Sprintf("%s#%d", d.Name, i+1)
			s.mu.Lock()
			busy := s.running[key]
			s.running[key] = true
			s.mu.Unlock()
			if busy {
				s.log.Warn("scheduled run skipped: the last one is still running", "workflow", d.Name, "schedule", sc.Cron)
				continue
			}
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				defer func() {
					s.mu.Lock()
					delete(s.running, key)
					s.mu.Unlock()
				}()
				if _, err := s.engine.Start(ctx, d.Name, sc.Inputs, Scheduled); err != nil {
					s.log.Error("scheduled run didn't start", "workflow", d.Name, "schedule", sc.Cron, "err", err)
				}
			}()
		}
	}
}
