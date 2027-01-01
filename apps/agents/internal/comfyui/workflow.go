// Package comfyui runs ComfyUI workflows: the image and video models on the
// home lab (FLUX 3 Image Klein now, FramePack next). A workflow is a file,
// one per use, holding the graph ComfyUI's API takes and which of its node
// inputs a run fills in; Client queues one on a ComfyUI server, which must
// have the workflow's models: a run fails if it doesn't. The fakes for
// tests are in comfyuitest. The comfyui skill says how to add
// a workflow.
package comfyui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
)

// maxWorkflowFile caps a workflow file: an exported graph is a few KiB.
const maxWorkflowFile = 1 << 20

// useName is what a use (a workflow file's name, without .json) looks like.
var useName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// Workflow is one use: a ComfyUI graph in API format and the node inputs a
// run fills in.
type Workflow struct {
	// Use is the file's name without .json, such as "text-to-image".
	Use string `json:"-"`
	// Description says what the use makes, for staff choosing one.
	Description string `json:"description"`
	// Inputs are what a run can set, by name ("prompt", "width"...).
	Inputs map[string]Input `json:"inputs"`
	// Output is the node whose files are the result, such as a SaveImage
	// or PreviewImage node.
	Output string `json:"output"`
	// Graph is the workflow as ComfyUI's "Export (API)" writes it: node id
	// to {"class_type", "inputs"}.
	Graph map[string]Node `json:"graph"`
}

// Node is one node of a graph in API format.
type Node struct {
	ClassType string         `json:"class_type"`
	Inputs    map[string]any `json:"inputs"`
	// Meta is what the export adds, such as the node's title; ComfyUI
	// ignores it.
	Meta map[string]any `json:"_meta,omitempty"`
}

// Input is a value a run can set, and every node input it goes into: a
// size, say, is in both the latent image and the sampler's shift.
type Input struct {
	// Type is "string" or "integer".
	Type string `json:"type"`
	// Default is used when a run leaves the input out. With no default, a
	// run must give it, except a seed, which is picked at random.
	Default any `json:"default,omitempty"`
	// Min, Max and MultipleOf limit an integer.
	Min        *int64 `json:"min,omitempty"`
	Max        *int64 `json:"max,omitempty"`
	MultipleOf int64  `json:"multiple_of,omitempty"`
	// MaxLength limits a string, in bytes.
	MaxLength int `json:"max_length,omitempty"`
	// Targets are the node inputs the value is written to.
	Targets []Target `json:"targets"`
}

// Target is one node input.
type Target struct {
	Node  string `json:"node"`
	Input string `json:"input"`
}

// LoadWorkflows reads every *.json file at the top of fsys as a workflow,
// named by its file, and checks each: an unknown field, a target that isn't
// in the graph or a missing output node is an error, so a broken file stops
// the service at start rather than failing a run.
func LoadWorkflows(fsys fs.FS) (map[string]*Workflow, error) {
	names, err := fs.Glob(fsys, "*.json")
	if err != nil {
		return nil, err
	}
	out := map[string]*Workflow{}
	for _, name := range names {
		w, err := loadWorkflow(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("workflow %s: %w", name, err)
		}
		out[w.Use] = w
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no workflow files (*.json)")
	}
	return out, nil
}

func loadWorkflow(fsys fs.FS, name string) (*Workflow, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, err
	}
	if len(data) > maxWorkflowFile {
		return nil, fmt.Errorf("over %d bytes", maxWorkflowFile)
	}
	use := strings.TrimSuffix(path.Base(name), ".json")
	if !useName.MatchString(use) {
		return nil, fmt.Errorf("name it with lower case letters, digits and dashes, such as text-to-image.json")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	var w Workflow
	if err := dec.Decode(&w); err != nil {
		return nil, err
	}
	w.Use = use
	return &w, w.check()
}

// check makes sure every input can be written and the output exists.
func (w *Workflow) check() error {
	if strings.TrimSpace(w.Description) == "" {
		return fmt.Errorf("no description")
	}
	if len(w.Graph) == 0 {
		return fmt.Errorf("no graph: paste ComfyUI's Export (API) file as \"graph\"")
	}
	for id, n := range w.Graph {
		if n.ClassType == "" || n.Inputs == nil {
			return fmt.Errorf("node %s has no class_type or inputs: is the graph in API format?", id)
		}
	}
	if _, ok := w.Graph[w.Output]; !ok {
		return fmt.Errorf("output node %q isn't in the graph", w.Output)
	}
	for name, in := range w.Inputs {
		if !inputName.MatchString(name) {
			return fmt.Errorf("input %q: name it with lower case letters, digits and _", name)
		}
		if len(in.Targets) == 0 {
			return fmt.Errorf("input %q has no targets", name)
		}
		for _, t := range in.Targets {
			n, ok := w.Graph[t.Node]
			if !ok {
				return fmt.Errorf("input %q: node %q isn't in the graph", name, t.Node)
			}
			if _, ok := n.Inputs[t.Input]; !ok {
				return fmt.Errorf("input %q: node %q (%s) has no input %q", name, t.Node, n.ClassType, t.Input)
			}
		}
		switch in.Type {
		case "string":
			if in.Default != nil {
				if _, ok := in.Default.(string); !ok {
					return fmt.Errorf("input %q: default isn't a string", name)
				}
			}
		case "integer":
			if in.MultipleOf < 0 || (in.Min != nil && in.Max != nil && *in.Min > *in.Max) {
				return fmt.Errorf("input %q: limits don't fit together", name)
			}
			if in.Default != nil {
				d, err := toInt(in.Default)
				if err != nil {
					return fmt.Errorf("input %q: default: %w", name, err)
				}
				if err := in.checkInt(d); err != nil {
					return fmt.Errorf("input %q: default %w", name, err)
				}
				in.Default = d
				w.Inputs[name] = in
			}
		default:
			return fmt.Errorf("input %q: type must be string or integer", name)
		}
	}
	return nil
}

var inputName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// InputNames are the workflow's inputs, sorted.
func (w *Workflow) InputNames() []string {
	names := make([]string, 0, len(w.Inputs))
	for name := range w.Inputs {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Resolve checks a run's values against the workflow's inputs and fills in
// defaults. It refuses a value the workflow has no input for, a string or
// integer out of its limits, and a missing input with no default (other
// than a seed, which the caller picks). The returned map holds a string or
// an int64 for each input.
func (w *Workflow) Resolve(values map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for name, v := range values {
		in, ok := w.Inputs[name]
		if !ok {
			return nil, fmt.Errorf("use %s has no %s", w.Use, name)
		}
		switch in.Type {
		case "string":
			s, ok := v.(string)
			if !ok {
				return nil, fmt.Errorf("%s must be text", name)
			}
			if in.MaxLength > 0 && len(s) > in.MaxLength {
				return nil, fmt.Errorf("%s must be at most %d characters for use %s", name, in.MaxLength, w.Use)
			}
			out[name] = s
		case "integer":
			n, err := toInt(v)
			if err != nil {
				return nil, fmt.Errorf("%s %w", name, err)
			}
			if err := in.checkInt(n); err != nil {
				return nil, fmt.Errorf("%s %w for use %s", name, err, w.Use)
			}
			out[name] = n
		}
	}
	for name, in := range w.Inputs {
		if _, ok := out[name]; ok {
			continue
		}
		if in.Default == nil {
			return nil, fmt.Errorf("use %s needs %s", w.Use, name)
		}
		out[name] = in.Default
	}
	return out, nil
}

func (in Input) checkInt(n int64) error {
	switch {
	case in.Min != nil && n < *in.Min:
		return fmt.Errorf("must be at least %d", *in.Min)
	case in.Max != nil && n > *in.Max:
		return fmt.Errorf("must be at most %d", *in.Max)
	case in.MultipleOf > 0 && n%in.MultipleOf != 0:
		return fmt.Errorf("must be a multiple of %d", in.MultipleOf)
	}
	return nil
}

// toInt reads a whole number from JSON (json.Number or float64) or Go.
func toInt(v any) (int64, error) {
	switch n := v.(type) {
	case int:
		return int64(n), nil
	case int64:
		return n, nil
	case json.Number:
		i, err := n.Int64()
		if err != nil {
			return 0, fmt.Errorf("must be a whole number")
		}
		return i, nil
	case float64:
		if n != float64(int64(n)) {
			return 0, fmt.Errorf("must be a whole number")
		}
		return int64(n), nil
	}
	return 0, fmt.Errorf("must be a whole number")
}

// Fill is the workflow's graph with values (from Resolve) written into
// their targets, ready to queue. The workflow itself is left as it was.
func (w *Workflow) Fill(values map[string]any) map[string]Node {
	g := make(map[string]Node, len(w.Graph))
	for id, n := range w.Graph {
		inputs := make(map[string]any, len(n.Inputs))
		for k, v := range n.Inputs {
			inputs[k] = v
		}
		g[id] = Node{ClassType: n.ClassType, Inputs: inputs}
	}
	for name, v := range values {
		for _, t := range w.Inputs[name].Targets {
			g[t.Node].Inputs[t.Input] = v
		}
	}
	return g
}
