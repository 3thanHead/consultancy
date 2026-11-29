package workflow

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// Status is where a run, or one of its steps, is.
type Status string

// Runs go pending → running → succeeded, failed or cancelled. Steps go
// pending → running → succeeded or failed, or pending → skipped.
const (
	Pending   Status = "pending"
	Running   Status = "running"
	Succeeded Status = "succeeded"
	Failed    Status = "failed"
	Cancelled Status = "cancelled"
	Skipped   Status = "skipped"
)

var (
	runTransitions = map[Status][]Status{
		Pending: {Running, Cancelled},
		Running: {Succeeded, Failed, Cancelled},
	}
	stepTransitions = map[Status][]Status{
		Pending: {Running, Skipped},
		Running: {Succeeded, Failed},
	}
)

// ErrInvalidTransition is returned for a move the state machine doesn't allow.
var ErrInvalidTransition = errors.New("invalid transition")

// Transition is one recorded status change of a run or (with Step) a step.
type Transition struct {
	Step   string    `json:"step,omitempty"`
	From   Status    `json:"from"`
	To     Status    `json:"to"`
	Actor  string    `json:"actor"`
	Reason string    `json:"reason"`
	At     time.Time `json:"at"`
}

// StepRun is one step of a run.
type StepRun struct {
	ID      string            `json:"id"`
	Uses    string            `json:"uses"`
	Status  Status            `json:"status"`
	Outputs map[string]string `json:"outputs,omitempty"`
	Error   string            `json:"error,omitempty"`
}

// Run is one execution of a workflow.
type Run struct {
	ID        string            `json:"id"`
	Workflow  string            `json:"workflow"`
	Status    Status            `json:"status"`
	Actor     string            `json:"actor"`
	Inputs    map[string]string `json:"inputs"`
	Outputs   map[string]string `json:"outputs,omitempty"`
	Steps     []StepRun         `json:"steps"`
	History   []Transition      `json:"history"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

// newRun returns a pending run with pending steps, its creation recorded.
func newRun(id string, d *Definition, inputs map[string]string, actor string, at time.Time) *Run {
	r := &Run{
		ID: id, Workflow: d.Name, Status: Pending, Actor: actor, Inputs: inputs,
		CreatedAt: at, UpdatedAt: at,
	}
	for _, s := range d.Steps {
		r.Steps = append(r.Steps, StepRun{ID: s.ID, Uses: s.Uses, Status: Pending})
	}
	r.History = []Transition{{To: Pending, Actor: actor, Reason: "created", At: at}}
	return r
}

// moveTo moves the run to status to, and records it.
func (r *Run) moveTo(to Status, actor, reason string, at time.Time) error {
	if !slices.Contains(runTransitions[r.Status], to) {
		return fmt.Errorf("%w: run %s can't go from %s to %s", ErrInvalidTransition, r.ID, r.Status, to)
	}
	r.History = append(r.History, Transition{From: r.Status, To: to, Actor: actor, Reason: reason, At: at})
	r.Status, r.UpdatedAt = to, at
	return nil
}

// moveStep moves step i to status to, and records it.
func (r *Run) moveStep(i int, to Status, actor, reason string, at time.Time) error {
	s := &r.Steps[i]
	if !slices.Contains(stepTransitions[s.Status], to) {
		return fmt.Errorf("%w: step %s of run %s can't go from %s to %s", ErrInvalidTransition, s.ID, r.ID, s.Status, to)
	}
	r.History = append(r.History, Transition{Step: s.ID, From: s.Status, To: to, Actor: actor, Reason: reason, At: at})
	s.Status, r.UpdatedAt = to, at
	return nil
}

// clone returns a deep copy, so a stored run can't be changed from outside
// the store.
func (r *Run) clone() *Run {
	c := *r
	c.Inputs = cloneMap(r.Inputs)
	c.Outputs = cloneMap(r.Outputs)
	c.Steps = slices.Clone(r.Steps)
	for i := range c.Steps {
		c.Steps[i].Outputs = cloneMap(r.Steps[i].Outputs)
	}
	c.History = slices.Clone(r.History)
	return &c
}

func cloneMap(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	c := make(map[string]string, len(m))
	for k, v := range m {
		c[k] = v
	}
	return c
}
