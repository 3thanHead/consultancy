// Package agents holds every agent the service runs, each in its own package
// below this one, and the registry that runs them by name.
package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

// ErrNotFound means no agent has the requested name.
var ErrNotFound = errors.New("no such agent")

// Agent is one agent the service runs. Run takes the agent's own JSON input
// and returns its output, which is sent back as JSON.
type Agent interface {
	Info() Info
	Run(ctx context.Context, input json.RawMessage) (any, error)
}

// Info describes an agent.
type Info struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// InputError is a problem with a run's input; the caller gets a 400 with its
// message.
type InputError struct{ msg string }

func (e *InputError) Error() string { return e.msg }

// Invalid returns an InputError.
func Invalid(format string, args ...any) error {
	return &InputError{msg: fmt.Sprintf(format, args...)}
}

// DecodeInput decodes a run's input into v, refusing unknown fields, and
// returns an InputError naming the expected shape when it doesn't fit.
func DecodeInput(input json.RawMessage, v any, shape string) error {
	if err := json.Unmarshal(input, v); err != nil {
		return Invalid("input must be a JSON object: %s", shape)
	}
	// A second pass with unknown fields disallowed catches typos.
	dec := json.NewDecoder(bytesReader(input))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return Invalid("input must be a JSON object: %s (%v)", shape, err)
	}
	return nil
}

// Registry runs agents by name.
type Registry struct {
	agents map[string]Agent
	infos  []Info
}

// NewRegistry holds the given agents. Their names must be unique.
func NewRegistry(list ...Agent) (*Registry, error) {
	r := &Registry{agents: map[string]Agent{}}
	for _, a := range list {
		info := a.Info()
		if info.Name == "" {
			return nil, errors.New("an agent has no name")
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
func (r *Registry) List() []Info { return r.infos }

// Run runs the named agent on input.
func (r *Registry) Run(ctx context.Context, name string, input json.RawMessage) (any, error) {
	a, ok := r.agents[name]
	if !ok {
		return nil, ErrNotFound
	}
	return a.Run(ctx, input)
}
