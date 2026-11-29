package workflow

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/3thanHead/consultancy/services/workflows/internal/adapter"
	"github.com/3thanHead/consultancy/services/workflows/internal/shell"
)

// System is the actor for transitions the engine makes on its own.
const System = "system"

var (
	// ErrUnknownWorkflow is returned for a workflow name that isn't loaded.
	ErrUnknownWorkflow = errors.New("unknown workflow")
	// ErrInvalidInput is returned for inputs that don't match the definition.
	ErrInvalidInput = errors.New("invalid input")
)

// Engine runs workflows.
type Engine struct {
	defs  map[string]*Definition
	reg   *adapter.Registry
	store Store
	log   *slog.Logger
	now   func() time.Time
}

// NewEngine returns an engine for defs, whose steps call reg's actions.
func NewEngine(defs map[string]*Definition, reg *adapter.Registry, store Store, log *slog.Logger) *Engine {
	return &Engine{defs: defs, reg: reg, store: store, log: log, now: time.Now}
}

// Definitions returns the loaded workflows, sorted by name.
func (e *Engine) Definitions() []*Definition {
	return slices.SortedFunc(maps.Values(e.defs), func(a, b *Definition) int { return cmp.Compare(a.Name, b.Name) })
}

// Definition returns one loaded workflow.
func (e *Engine) Definition(name string) (*Definition, bool) {
	d, ok := e.defs[name]
	return d, ok
}

// Get returns a run, or ErrNotFound.
func (e *Engine) Get(ctx context.Context, id string) (*Run, error) {
	return e.store.Get(ctx, id)
}

// Start runs workflow name with inputs, on behalf of actor, and returns the
// finished run. A step that fails fails the run and skips the steps after
// it; that's a failed run, not an error. The error is for a run that
// couldn't start (ErrUnknownWorkflow, ErrInvalidInput) or couldn't be saved.
//
// Runs are synchronous for now; timers and waiting steps come with #59.
func (e *Engine) Start(ctx context.Context, name string, inputs map[string]string, actor string) (*Run, error) {
	d, ok := e.defs[name]
	if !ok {
		return nil, fmt.Errorf("%w %q", ErrUnknownWorkflow, name)
	}
	resolved, err := resolveInputs(d, inputs)
	if err != nil {
		return nil, err
	}
	id, err := newID()
	if err != nil {
		return nil, err
	}

	r := newRun(id, d, resolved, actor, e.now())
	if err := e.store.Save(context.WithoutCancel(ctx), r); err != nil {
		return nil, fmt.Errorf("save run: %w", err)
	}
	if err := e.execute(ctx, d, r); err != nil {
		return nil, err
	}
	// Values aren't logged: inputs and outputs can hold personal data.
	e.log.Info("workflow run finished", "run", r.ID, "workflow", r.Workflow, "status", r.Status)
	return r, nil
}

func (e *Engine) execute(ctx context.Context, d *Definition, r *Run) error {
	// Each change is saved as it happens, so a run's progress can be read
	// while it runs. Saves outlive a cancelled request, so a cancelled run is
	// still recorded as cancelled.
	saveCtx := context.WithoutCancel(ctx)
	step := func(err error) error {
		if err != nil {
			return err
		}
		if err := e.store.Save(saveCtx, r); err != nil {
			return fmt.Errorf("save run %s: %w", r.ID, err)
		}
		return nil
	}

	if err := step(r.moveTo(Running, r.Actor, "started", e.now())); err != nil {
		return err
	}
	outputs := map[string]map[string]string{}
	var failed, cancelled string // why the remaining steps are skipped
	for i, s := range d.Steps {
		if failed == "" && cancelled == "" && ctx.Err() != nil {
			cancelled = "the run was cancelled: " + ctx.Err().Error()
		}
		if failed != "" || cancelled != "" {
			if err := step(r.moveStep(i, Skipped, System, failed+cancelled, e.now())); err != nil {
				return err
			}
			continue
		}

		if err := step(r.moveStep(i, Running, System, "started", e.now())); err != nil {
			return err
		}
		out, err := e.runStep(ctx, s, r.Inputs, outputs)
		if err != nil {
			r.Steps[i].Error = err.Error()
			if err := step(r.moveStep(i, Failed, System, err.Error(), e.now())); err != nil {
				return err
			}
			if ctx.Err() != nil {
				// The step failed because the run was cancelled.
				cancelled = "the run was cancelled: " + ctx.Err().Error()
			} else {
				failed = fmt.Sprintf("step %s failed", s.ID)
			}
			e.log.Warn("workflow step failed", "run", r.ID, "workflow", r.Workflow, "step", s.ID)
			continue
		}
		outputs[s.ID] = out
		r.Steps[i].Outputs = out
		if err := step(r.moveStep(i, Succeeded, System, "finished", e.now())); err != nil {
			return err
		}
	}

	switch {
	case failed != "":
		return step(r.moveTo(Failed, System, failed, e.now()))
	case cancelled != "":
		return step(r.moveTo(Cancelled, System, cancelled, e.now()))
	}
	r.Outputs = map[string]string{}
	for name, o := range d.Outputs {
		r.Outputs[name] = expand(o.Value, r.Inputs, outputs)
	}
	return step(r.moveTo(Succeeded, System, "all steps succeeded", e.now()))
}

// runStep calls the step's action or runs its script, within the step's
// timeout, and checks it returned exactly its declared outputs.
func (e *Engine) runStep(ctx context.Context, s Step, inputs map[string]string, outputs map[string]map[string]string) (map[string]string, error) {
	timeout := cmp.Or(s.timeout, DefaultTimeout) // set by Parse
	stepCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	what, declared := s.Uses, s.Outputs
	var out map[string]string
	var err error
	if s.Run != "" {
		what = "the script"
		env := map[string]string{}
		for key, v := range s.Env {
			env[key] = expand(v, inputs, outputs)
		}
		out, err = shell.Run(stepCtx, s.Run, env, s.Outputs)
	} else {
		action, ok := e.reg.Lookup(s.Uses)
		if !ok {
			return nil, fmt.Errorf("no action %q", s.Uses) // checked at load time
		}
		declared = action.Outputs
		in := map[string]string{}
		for key := range action.Inputs {
			in[key] = expand(s.With[key], inputs, outputs)
		}
		out, err = action.Run(stepCtx, in)
	}
	if err != nil {
		// The step's own timeout, rather than the run being cancelled.
		if ctx.Err() == nil && errors.Is(stepCtx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("the step took longer than its %s timeout", timeout)
		}
		return nil, err
	}
	for _, name := range declared {
		if _, ok := out[name]; !ok {
			return nil, fmt.Errorf("%s didn't return its output %q", what, name)
		}
	}
	for name := range out {
		if !slices.Contains(declared, name) {
			return nil, fmt.Errorf("%s returned an undeclared output %q", what, name)
		}
	}
	return out, nil
}

// resolveInputs checks inputs against the definition and fills in defaults.
// An optional input with no default and no value is "".
func resolveInputs(d *Definition, inputs map[string]string) (map[string]string, error) {
	var errs []error
	for name := range inputs {
		if _, ok := d.Inputs[name]; !ok {
			errs = append(errs, fmt.Errorf("%w: %q isn't an input of %s", ErrInvalidInput, name, d.Name))
		}
	}
	resolved := map[string]string{}
	for name, in := range d.Inputs {
		v, ok := inputs[name]
		switch {
		case ok:
			resolved[name] = v
		case in.Required:
			errs = append(errs, fmt.Errorf("%w: %q is required", ErrInvalidInput, name))
		case in.Default != nil:
			resolved[name] = *in.Default
		default:
			resolved[name] = ""
		}
	}
	slices.SortFunc(errs, func(a, b error) int { return cmp.Compare(a.Error(), b.Error()) })
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return resolved, nil
}

func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("run id: %w", err)
	}
	return hex.EncodeToString(b), nil
}
