// Package workflow loads workflow definitions from YAML and runs them.
//
// A workflow is a black box with declared inputs and outputs that runs a
// series of steps, like a GitHub Actions workflow. Each step calls an action
// from an adapter (package adapter) or runs a Bash script (package shell),
// and a workflow can run on a schedule. The format is described in
// services/workflows/README.md.
package workflow

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/3thanHead/consultancy/services/workflows/internal/adapter"
	"github.com/3thanHead/consultancy/services/workflows/internal/shell"
)

// Definition is one workflow template.
type Definition struct {
	Name        string            `yaml:"name" json:"name"`
	Description string            `yaml:"description" json:"description"`
	Inputs      map[string]Input  `yaml:"inputs" json:"inputs"`
	Outputs     map[string]Output `yaml:"outputs" json:"outputs"`
	Steps       []Step            `yaml:"steps" json:"steps,omitempty"`
	Schedule    []Schedule        `yaml:"schedule" json:"schedule,omitempty"`
}

// Schedule starts the workflow at the times its cron expression names, in
// UTC, with fixed inputs.
type Schedule struct {
	Cron   string            `yaml:"cron" json:"cron"`
	Inputs map[string]string `yaml:"inputs" json:"inputs,omitempty"`

	cron cron
}

// Input is a value the caller passes when starting a run.
type Input struct {
	Description string  `yaml:"description" json:"description"`
	Required    bool    `yaml:"required" json:"required"`
	Default     *string `yaml:"default" json:"default,omitempty"`
}

// Output is a value the run returns, usually a step's output.
type Output struct {
	Description string `yaml:"description" json:"description"`
	Value       string `yaml:"value" json:"value"`
}

// Step either calls one action (Uses, with its inputs in With) or runs a
// Bash script (Run, with its values in Env and the names of what it returns
// in Outputs).
type Step struct {
	ID      string            `yaml:"id" json:"id"`
	Name    string            `yaml:"name" json:"name"`
	Uses    string            `yaml:"uses" json:"uses,omitempty"`
	With    map[string]string `yaml:"with" json:"with,omitempty"`
	Run     string            `yaml:"run" json:"run,omitempty"`
	Env     map[string]string `yaml:"env" json:"env,omitempty"`
	Outputs []string          `yaml:"outputs" json:"outputs,omitempty"`
	// Timeout is a Go duration such as 30s or 5m; DefaultTimeout if empty.
	Timeout string `yaml:"timeout" json:"timeout,omitempty"`

	timeout time.Duration
}

const (
	// DefaultTimeout is how long a step may take when it doesn't say.
	DefaultTimeout = time.Minute
	// MaxTimeout is the longest timeout a step can set.
	MaxTimeout = time.Hour
)

var (
	workflowName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	identifier   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)
	envName      = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// Parse reads and validates one workflow. Every problem found is returned,
// joined, so a template can be fixed in one pass.
func Parse(data []byte, reg *adapter.Registry) (*Definition, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var d Definition
	if err := dec.Decode(&d); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("the file is empty")
		}
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("only one workflow per file (found another YAML document)")
	}
	if err := d.validate(reg); err != nil {
		return nil, err
	}
	return &d, nil
}

func (d *Definition) validate(reg *adapter.Registry) error {
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	switch {
	case !workflowName.MatchString(d.Name):
		fail("name %q: use lowercase letters, digits and dashes", d.Name)
	case d.Name == "runs":
		fail(`name "runs" is reserved by the API`)
	}

	for name, in := range d.Inputs {
		if !identifier.MatchString(name) {
			fail("input %q: use letters, digits, - and _", name)
		}
		if in.Required && in.Default != nil {
			fail("input %q: a required input can't have a default", name)
		}
	}

	if len(d.Steps) == 0 {
		fail("a workflow needs at least one step")
	}
	// The outputs of each step seen so far, by step id.
	outputs := map[string][]string{}
	for i, s := range d.Steps {
		where := fmt.Sprintf("step %d (%q)", i+1, s.ID)
		if !identifier.MatchString(s.ID) {
			fail("%s: id: use letters, digits, - and _", where)
		}
		if _, dup := outputs[s.ID]; dup {
			fail("%s: the id is used by an earlier step", where)
		}
		d.Steps[i].timeout = DefaultTimeout
		if s.Timeout != "" {
			t, err := time.ParseDuration(s.Timeout)
			if err != nil || t <= 0 || t > MaxTimeout {
				fail("%s: timeout %q: use a duration such as 30s or 5m, up to %s", where, s.Timeout, MaxTimeout)
			}
			d.Steps[i].timeout = t
		}
		switch {
		case s.Uses != "" && s.Run != "":
			fail("%s: set uses or run, not both", where)
			outputs[s.ID] = nil
		case s.Run != "":
			for _, err := range s.validateRun() {
				fail("%s: %v", where, err)
			}
			for key, v := range s.Env {
				for _, err := range d.checkRefs(v, outputs) {
					fail("%s: env.%s: %v", where, key, err)
				}
			}
			outputs[s.ID] = s.Outputs
		case s.Uses == "":
			fail("%s: set uses (an action) or run (a Bash script)", where)
			outputs[s.ID] = nil
		default:
			if len(s.Env) > 0 || len(s.Outputs) > 0 {
				fail("%s: env and outputs are for run steps; give an action its values with with", where)
			}
			outputs[s.ID] = d.validateUses(where, s, reg, outputs, fail)
		}
	}

	for i, sc := range d.Schedule {
		where := fmt.Sprintf("schedule %d", i+1)
		c, err := parseCron(sc.Cron)
		if err != nil {
			fail("%s: %v", where, err)
		}
		d.Schedule[i].cron = c
		for name, v := range sc.Inputs {
			if strings.Contains(v, "${{") {
				fail("%s: inputs.%s: a schedule's inputs are fixed values; ${{ }} isn't expanded", where, name)
			}
		}
		if _, err := resolveInputs(d, sc.Inputs); err != nil {
			fail("%s: %v", where, err)
		}
	}

	for name, out := range d.Outputs {
		if !identifier.MatchString(name) {
			fail("output %q: use letters, digits, - and _", name)
		}
		for _, err := range d.checkRefs(out.Value, outputs) {
			fail("output %q: %v", name, err)
		}
	}
	return errors.Join(errs...)
}

// validateUses checks an action step against its action, and returns the
// action's outputs (nil if there's no such action).
func (d *Definition) validateUses(where string, s Step, reg *adapter.Registry, outputs map[string][]string, fail func(string, ...any)) []string {
	action, ok := reg.Lookup(s.Uses)
	if !ok {
		fail("%s: uses %q: no such action (have %v)", where, s.Uses, reg.Names())
		return nil
	}
	for key := range s.With {
		if _, ok := action.Inputs[key]; !ok {
			fail("%s: with.%s: %s has no input %q", where, key, s.Uses, key)
		}
	}
	for key, in := range action.Inputs {
		if _, ok := s.With[key]; in.Required && !ok {
			fail("%s: with.%s is required by %s", where, key, s.Uses)
		}
	}
	for key, v := range s.With {
		for _, err := range d.checkRefs(v, outputs) {
			fail("%s: with.%s: %v", where, key, err)
		}
	}
	return action.Outputs
}

// validateRun checks a script step's own fields.
func (s Step) validateRun() []error {
	var errs []error
	if len(s.With) > 0 {
		errs = append(errs, errors.New("with is for uses steps; pass values to a script with env"))
	}
	// Values are passed as environment variables, never pasted into the
	// script, so an input can't change what the script runs.
	if strings.Contains(s.Run, "${{") {
		errs = append(errs, errors.New(`run: ${{ }} isn't expanded in a script; pass the value with env and use "$NAME"`))
	}
	for key := range s.Env {
		switch {
		case !envName.MatchString(key):
			errs = append(errs, fmt.Errorf("env.%s: use letters, digits and _", key))
		case slices.Contains(shell.Reserved, key):
			errs = append(errs, fmt.Errorf("env.%s: set by the engine, so a step can't set it", key))
		}
	}
	seen := map[string]bool{}
	for _, name := range s.Outputs {
		switch {
		case !identifier.MatchString(name):
			errs = append(errs, fmt.Errorf("outputs: %q: use letters, digits, - and _", name))
		case seen[name]:
			errs = append(errs, fmt.Errorf("outputs: %q is listed twice", name))
		}
		seen[name] = true
	}
	return errs
}

// checkRefs checks that every reference in v is a declared input or an output
// of an earlier step (those in outputs).
func (d *Definition) checkRefs(v string, outputs map[string][]string) []error {
	refs, err := parseRefs(v)
	if err != nil {
		return []error{err}
	}
	var errs []error
	for _, r := range refs {
		if r.step == "" {
			if _, ok := d.Inputs[r.name]; !ok {
				errs = append(errs, fmt.Errorf("inputs.%s isn't a declared input", r.name))
			}
			continue
		}
		outs, ok := outputs[r.step]
		switch {
		case !ok:
			errs = append(errs, fmt.Errorf("steps.%s: no earlier step has that id", r.step))
		case outs != nil && !slices.Contains(outs, r.name):
			errs = append(errs, fmt.Errorf("steps.%s.outputs.%s: that step's action has outputs %v", r.step, r.name, outs))
		}
	}
	return errs
}

// Load reads every *.yml file in fsys. An invalid file, or two files with
// the same workflow name, fails the whole load, with an error naming the
// file. Templates use the .yml extension only, so a *.yaml file is rejected
// rather than silently skipped.
func Load(fsys fs.FS, reg *adapter.Registry) (map[string]*Definition, error) {
	files, err := fs.Glob(fsys, "*.yml")
	if err != nil {
		return nil, err
	}
	if other, _ := fs.Glob(fsys, "*.yaml"); len(other) > 0 {
		return nil, fmt.Errorf("%s: name workflow templates *.yml", strings.Join(other, ", "))
	}

	defs := map[string]*Definition{}
	from := map[string]string{}
	var errs []error
	for _, f := range files {
		data, err := fs.ReadFile(fsys, f)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", f, err))
			continue
		}
		d, err := Parse(data, reg)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path.Base(f), err))
			continue
		}
		if other, dup := from[d.Name]; dup {
			errs = append(errs, fmt.Errorf("%s: workflow %q is already defined in %s", f, d.Name, other))
			continue
		}
		defs[d.Name], from[d.Name] = d, f
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return defs, nil
}
