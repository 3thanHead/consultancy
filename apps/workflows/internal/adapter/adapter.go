// Package adapter defines the actions workflow steps call. An adapter groups
// the actions for one integration (kv, text, and later sql, blob, ...), and a
// step names one as `uses: adapter/action`.
//
// Integration adapters follow the local-first rule: the backend is picked by
// an env var, and the default is a local implementation (memory, a local
// directory, or a container from docker-compose.yml).
package adapter

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
)

// Input describes one value a step passes to an action with `with`.
type Input struct {
	Description string `json:"description"`
	Required    bool   `json:"required"`
}

// Action is one thing a step can do. It declares its inputs and outputs, so
// a workflow is checked against them when it loads.
type Action struct {
	Description string           `json:"description"`
	Inputs      map[string]Input `json:"inputs"`
	Outputs     []string         `json:"outputs"`
	// Run does the work. It gets every declared input (missing optional ones
	// as ""), and must return every declared output and nothing else. Its
	// error is stored on the run, so it must not contain input values.
	Run func(ctx context.Context, in map[string]string) (map[string]string, error) `json:"-"`
}

// Adapter is a named group of actions.
type Adapter struct {
	Name    string
	Actions map[string]Action
}

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// Registry looks actions up by "adapter/action".
type Registry struct {
	actions map[string]Action
}

// NewRegistry returns a registry of the adapters' actions. Names must be
// lowercase identifiers, and each adapter is registered once.
func NewRegistry(adapters ...Adapter) (*Registry, error) {
	r := &Registry{actions: map[string]Action{}}
	seen := map[string]bool{}
	for _, a := range adapters {
		if !namePattern.MatchString(a.Name) {
			return nil, fmt.Errorf("adapter name %q: use lowercase letters, digits, - and _", a.Name)
		}
		if seen[a.Name] {
			return nil, fmt.Errorf("adapter %q is registered twice", a.Name)
		}
		seen[a.Name] = true
		for name, action := range a.Actions {
			if !namePattern.MatchString(name) {
				return nil, fmt.Errorf("action %s/%s: use lowercase letters, digits, - and _", a.Name, name)
			}
			if action.Run == nil {
				return nil, fmt.Errorf("action %s/%s has no Run function", a.Name, name)
			}
			r.actions[a.Name+"/"+name] = action
		}
	}
	return r, nil
}

// Lookup returns the action a step's `uses` names.
func (r *Registry) Lookup(uses string) (Action, bool) {
	a, ok := r.actions[uses]
	return a, ok
}

// Names returns every "adapter/action", sorted.
func (r *Registry) Names() []string {
	return slices.Sorted(maps.Keys(r.actions))
}
