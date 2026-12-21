// Package registry is the service layer for agents: it holds every agent
// the service runs, lists them, and runs one by name. The HTTP API (and
// later scheduled runs) go through it, never to an agent directly, so what
// applies to every run (logging, and later run history and limits) lives
// here once.
package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
)

// ErrNotFound means no agent has the requested name.
var ErrNotFound = errors.New("no such agent")

// Registry runs agents by name.
type Registry struct {
	agents map[string]agentkit.Agent
	infos  []agentkit.Info
	log    *slog.Logger
}

// New holds the given agents. Their names must be unique.
func New(log *slog.Logger, list ...agentkit.Agent) (*Registry, error) {
	r := &Registry{agents: map[string]agentkit.Agent{}, log: log}
	for _, a := range list {
		info := a.Info()
		if info.Name == "" {
			return nil, errors.New("an agent has no name")
		}
		if info.Input == nil {
			return nil, fmt.Errorf("agent %q has no input schema: set Info.Input with agentkit.InputSchema", info.Name)
		}
		if _, dup := r.agents[info.Name]; dup {
			return nil, fmt.Errorf("two agents are named %q", info.Name)
		}
		r.agents[info.Name] = a
		r.infos = append(r.infos, info)
	}
	sort.Slice(r.infos, func(i, j int) bool { return r.infos[i].Name < r.infos[j].Name })
	return r, nil
}

// List describes every agent, by name.
func (r *Registry) List() []agentkit.Info { return r.infos }

// Run runs the named agent on input, and logs the run: the agent, how long
// it took, and whether it failed. The input and output aren't logged: they
// can hold what people typed and what the web said.
func (r *Registry) Run(ctx context.Context, name string, input json.RawMessage) (any, error) {
	a, ok := r.agents[name]
	if !ok {
		return nil, ErrNotFound
	}
	start := time.Now()
	out, err := a.Run(ctx, input)
	attrs := []any{"agent", name, "duration", time.Since(start).Round(time.Millisecond)}
	var inputErr *agentkit.InputError
	switch {
	case errors.As(err, &inputErr):
		r.log.InfoContext(ctx, "agent run refused its input", append(attrs, "error", err)...)
	case err != nil:
		r.log.WarnContext(ctx, "agent run failed", append(attrs, "error", err)...)
	default:
		r.log.InfoContext(ctx, "agent run", attrs...)
	}
	return out, err
}
