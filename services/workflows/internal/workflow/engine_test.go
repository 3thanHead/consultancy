package workflow

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/3thanHead/consultancy/services/workflows/templates"
)

func newTestEngine(t *testing.T, src ...string) *Engine {
	t.Helper()
	reg := testRegistry(t)
	defs := map[string]*Definition{}
	for _, s := range src {
		d := mustParse(t, reg, s)
		defs[d.Name] = d
	}
	return NewEngine(defs, reg, NewMemoryStore(), discard())
}

func statuses(r *Run) []Status {
	var s []Status
	for _, st := range r.Steps {
		s = append(s, st.Status)
	}
	return s
}

func TestClientIntake(t *testing.T) {
	reg := testRegistry(t)
	defs, err := Load(templates.FS, reg)
	if err != nil {
		t.Fatal(err)
	}
	e := NewEngine(defs, reg, NewMemoryStore(), discard())

	r, err := e.Start(context.Background(), "client-intake",
		map[string]string{"name": "Ada", "email": "  Ada@Example.COM "}, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != Succeeded {
		t.Fatalf("status = %s, steps %+v", r.Status, r.Steps)
	}
	if got := r.Outputs["email"]; got != "ada@example.com" {
		t.Errorf("email = %q", got)
	}
	if got := r.Outputs["intake_key"]; got != "intake/independent/ada@example.com" {
		t.Errorf("intake_key = %q (company should default to independent)", got)
	}

	r, err = e.Start(context.Background(), "client-intake",
		map[string]string{"name": "Ada", "email": "not an email"}, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != Failed || r.Steps[0].Error != "value is not a valid email address" {
		t.Errorf("status = %s, step 1 = %+v", r.Status, r.Steps[0])
	}
}

func TestRunSucceeds(t *testing.T) {
	e := newTestEngine(t, valid)
	r, err := e.Start(context.Background(), "ok", map[string]string{"a": "hi"}, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != Succeeded || r.Outputs["out"] != "hi" {
		t.Errorf("run = %+v", r)
	}
	// created, started, and started + succeeded for each step, then succeeded.
	if len(r.History) != 7 {
		t.Errorf("history has %d transitions, want 7: %+v", len(r.History), r.History)
	}
	if last := r.History[len(r.History)-1]; last.To != Succeeded || last.Step != "" {
		t.Errorf("last transition = %+v", last)
	}

	stored, err := e.Get(context.Background(), r.ID)
	if err != nil || stored.Status != Succeeded || len(stored.History) != 7 {
		t.Errorf("stored = %+v, %v", stored, err)
	}
}

func TestFailedStepSkipsTheRest(t *testing.T) {
	e := newTestEngine(t, `
name: f
steps:
  - {id: one, uses: test/echo, with: {value: x}}
  - {id: two, uses: test/fail}
  - {id: three, uses: test/echo, with: {value: x}}
outputs:
  o: {value: "${{ steps.one.outputs.value }}"}
`)
	r, err := e.Start(context.Background(), "f", nil, "alice")
	if err != nil {
		t.Fatal(err)
	}
	want := []Status{Succeeded, Failed, Skipped}
	if r.Status != Failed || !equal(statuses(r), want) {
		t.Errorf("run %s, steps %v, want failed and %v", r.Status, statuses(r), want)
	}
	if r.Steps[1].Error != "it broke" {
		t.Errorf("step error = %q", r.Steps[1].Error)
	}
	if r.Outputs != nil {
		t.Errorf("a failed run has outputs: %v", r.Outputs)
	}
}

func TestBadActionOutputsFailTheStep(t *testing.T) {
	for uses, want := range map[string]string{
		"test/undeclared": `undeclared output "secret"`,
		"test/missing":    `didn't return its output "value"`,
	} {
		e := newTestEngine(t, "name: x\nsteps:\n  - {id: one, uses: "+uses+"}\n")
		r, err := e.Start(context.Background(), "x", nil, "alice")
		if err != nil {
			t.Fatal(err)
		}
		if r.Status != Failed || !strings.Contains(r.Steps[0].Error, want) {
			t.Errorf("%s: status %s, error %q, want %q", uses, r.Status, r.Steps[0].Error, want)
		}
	}
}

func TestCancelledRun(t *testing.T) {
	e := newTestEngine(t, valid)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r, err := e.Start(ctx, "ok", map[string]string{"a": "hi"}, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != Cancelled || !equal(statuses(r), []Status{Skipped, Skipped}) {
		t.Errorf("run %s, steps %v", r.Status, statuses(r))
	}
	if stored, _ := e.Get(context.Background(), r.ID); stored.Status != Cancelled {
		t.Errorf("stored status = %s, want cancelled", stored.Status)
	}
}

func TestStartRejects(t *testing.T) {
	e := newTestEngine(t, valid)
	ctx := context.Background()
	if _, err := e.Start(ctx, "nope", nil, "alice"); !errors.Is(err, ErrUnknownWorkflow) {
		t.Errorf("unknown workflow: err = %v", err)
	}
	if _, err := e.Start(ctx, "ok", nil, "alice"); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), `"a" is required`) {
		t.Errorf("missing input: err = %v", err)
	}
	if _, err := e.Start(ctx, "ok", map[string]string{"a": "x", "b": "y"}, "alice"); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), `"b" isn't an input`) {
		t.Errorf("unknown input: err = %v", err)
	}
}

func TestValuesAreNotLogged(t *testing.T) {
	var buf bytes.Buffer
	reg := testRegistry(t)
	defs, _ := Load(templates.FS, reg)
	e := NewEngine(defs, reg, NewMemoryStore(), slog.New(slog.NewTextHandler(&buf, nil)))
	for _, email := range []string{"secret@example.com", "secret-not-an-email"} {
		if _, err := e.Start(context.Background(), "client-intake", map[string]string{"name": "Secret Name", "email": email}, "alice"); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Contains(buf.String(), "ecret") {
		t.Errorf("the log has input values:\n%s", buf.String())
	}
	if !strings.Contains(buf.String(), "workflow step failed") {
		t.Errorf("the log is missing the failed step:\n%s", buf.String())
	}
}

func TestStoreReturnsCopies(t *testing.T) {
	e := newTestEngine(t, valid)
	r, _ := e.Start(context.Background(), "ok", map[string]string{"a": "hi"}, "alice")
	r.Outputs["out"] = "changed"
	r.History[0].Actor = "mallory"
	stored, _ := e.Get(context.Background(), r.ID)
	if stored.Outputs["out"] != "hi" || stored.History[0].Actor != "alice" {
		t.Errorf("changing a returned run changed the stored one: %+v", stored)
	}
	if _, err := e.Get(context.Background(), "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing run: err = %v", err)
	}
}

func equal(a, b []Status) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestCancelledDuringAStep(t *testing.T) {
	e := newTestEngine(t, "name: x\nsteps:\n  - {id: one, uses: test/block}\n  - {id: two, uses: test/echo, with: {value: x}}\n")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	r, err := e.Start(ctx, "x", nil, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != Cancelled || !equal(statuses(r), []Status{Failed, Skipped}) {
		t.Errorf("run %s, steps %v; want cancelled, [failed skipped]", r.Status, statuses(r))
	}
}

func TestScriptStep(t *testing.T) {
	e := newTestEngine(t, `
name: script
inputs:
  name: {required: true}
steps:
  - id: greet
    run: |
      echo "greeting=hello $NAME" >> "$WORKFLOW_OUTPUT"
    env: {NAME: "${{ inputs.name }}"}
    outputs: [greeting]
  - id: echo
    uses: test/echo
    with: {value: "${{ steps.greet.outputs.greeting }}"}
outputs:
  out: {value: "${{ steps.echo.outputs.value }}"}
`)
	r, err := e.Start(context.Background(), "script", map[string]string{"name": `Ada"; exit 1; "`}, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != Succeeded || r.Outputs["out"] != `hello Ada"; exit 1; "` {
		t.Errorf("run %s, outputs %v, steps %+v", r.Status, r.Outputs, r.Steps)
	}
}

func TestScriptStepFailures(t *testing.T) {
	cases := map[string]struct{ step, want string }{
		"exit":    {"run: 'echo nope >&2; exit 2'", "the script exited with status 2: nope"},
		"missing": {"run: 'true'\n    outputs: [a]", `the script didn't return its output "a"`},
		"timeout": {"run: 'sleep 10'\n    timeout: 100ms", "the step took longer than its 100ms timeout"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			e := newTestEngine(t, "name: x\nsteps:\n  - id: one\n    "+c.step+"\n  - {id: two, uses: test/echo, with: {value: x}}\n")
			r, err := e.Start(context.Background(), "x", nil, "alice")
			if err != nil {
				t.Fatal(err)
			}
			if r.Status != Failed || r.Steps[0].Error != c.want || r.Steps[1].Status != Skipped {
				t.Errorf("run %s, steps %+v; want failed with %q", r.Status, r.Steps, c.want)
			}
		})
	}
}

func TestActionTimeout(t *testing.T) {
	e := newTestEngine(t, "name: x\nsteps:\n  - {id: one, uses: test/block, timeout: 50ms}\n")
	r, err := e.Start(context.Background(), "x", nil, "alice")
	if err != nil {
		t.Fatal(err)
	}
	// The step's own timeout fails the run; it isn't a cancelled run.
	if r.Status != Failed || r.Steps[0].Error != "the step took longer than its 50ms timeout" {
		t.Errorf("run %s, steps %+v", r.Status, r.Steps)
	}
}

func TestServiceCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/readyz" {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()
	reg := testRegistry(t)
	defs, err := Load(templates.FS, reg)
	if err != nil {
		t.Fatal(err)
	}
	e := NewEngine(defs, reg, NewMemoryStore(), discard())

	r, err := e.Start(context.Background(), "service-check", map[string]string{"url": srv.URL + "/readyz"}, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != Succeeded || r.Outputs["status"] != "200" || r.Outputs["seconds"] == "" {
		t.Errorf("run %s, outputs %v, steps %+v", r.Status, r.Outputs, r.Steps)
	}

	r, _ = e.Start(context.Background(), "service-check", map[string]string{"url": srv.URL + "/down"}, "alice")
	if r.Status != Failed || !strings.Contains(r.Steps[0].Error, "503") {
		t.Errorf("a 503 should fail the request step: run %s, steps %+v", r.Status, r.Steps)
	}
	r, _ = e.Start(context.Background(), "service-check", map[string]string{"url": srv.URL + "/readyz", "limit": "0"}, "alice")
	if r.Status != Failed || r.Steps[1].Error != "it took longer than the limit" {
		t.Errorf("a zero limit should fail the speed step: run %s, steps %+v", r.Status, r.Steps)
	}
}
