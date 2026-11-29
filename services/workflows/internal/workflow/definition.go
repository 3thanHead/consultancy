// Package workflow loads workflow definitions from YAML and runs them.
//
// A workflow is a black box with declared inputs and outputs that runs a
// series of steps, like a GitHub Actions workflow. Each step calls an action
// from an adapter (package adapter). The format is described in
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

	"go.yaml.in/yaml/v3"

	"github.com/3thanHead/consultancy/services/workflows/internal/adapter"
)

// Definition is one workflow template.
type Definition struct {
	Name        string            `yaml:"name" json:"name"`
	Description string            `yaml:"description" json:"description"`
	Inputs      map[string]Input  `yaml:"inputs" json:"inputs"`
	Outputs     map[string]Output `yaml:"outputs" json:"outputs"`
	Steps       []Step            `yaml:"steps" json:"steps,omitempty"`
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

// Step calls one action.
type Step struct {
	ID   string            `yaml:"id" json:"id"`
	Name string            `yaml:"name" json:"name"`
	Uses string            `yaml:"uses" json:"uses"`
	With map[string]string `yaml:"with" json:"with,omitempty"`
}

var (
	workflowName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	identifier   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)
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
		action, ok := reg.Lookup(s.Uses)
		if !ok {
			fail("%s: uses %q: no such action (have %v)", where, s.Uses, reg.Names())
			outputs[s.ID] = nil
			continue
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
		outputs[s.ID] = action.Outputs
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
