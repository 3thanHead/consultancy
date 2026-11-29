package workflow

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/3thanHead/consultancy/services/workflows/templates"
)

func TestTemplatesLoad(t *testing.T) {
	defs, err := Load(templates.FS, testRegistry(t))
	if err != nil {
		t.Fatalf("the templates don't load: %v", err)
	}
	if _, ok := defs["client-intake"]; !ok {
		t.Fatalf("client-intake not loaded; have %v", defs)
	}
}

const valid = `
name: ok
inputs:
  a: {required: true}
steps:
  - id: one
    uses: test/echo
    with: {value: "${{ inputs.a }}"}
  - id: two
    uses: test/echo
    with: {value: "${{ steps.one.outputs.value }}"}
outputs:
  out: {value: "${{ steps.two.outputs.value }}"}
`

func TestParseValid(t *testing.T) {
	d := mustParse(t, testRegistry(t), valid)
	if d.Name != "ok" || len(d.Steps) != 2 || d.Outputs["out"].Value == "" {
		t.Errorf("parsed %+v", d)
	}
}

func TestScalarsReadAsStrings(t *testing.T) {
	d := mustParse(t, testRegistry(t), `
name: ok
steps:
  - id: one
    uses: test/echo
    with: {value: 3, extra: true}
`)
	if got := d.Steps[0].With; got["value"] != "3" || got["extra"] != "true" {
		t.Errorf("with = %v, want strings 3 and true", got)
	}
}

func TestParseRejects(t *testing.T) {
	step := "steps:\n  - {id: one, uses: test/echo, with: {value: x}}\n"
	cases := map[string]struct{ src, want string }{
		"empty":            {"", "empty"},
		"unknown key":      {"name: x\ncolour: red\n" + step, "colour"},
		"two documents":    {"name: x\n" + step + "---\nname: y\n", "one workflow per file"},
		"bad name":         {"name: Not OK\n" + step, "lowercase"},
		"reserved name":    {"name: runs\n" + step, "reserved"},
		"no steps":         {"name: x\n", "at least one step"},
		"required default": {"name: x\ninputs:\n  a: {required: true, default: b}\n" + step, "can't have a default"},
		"duplicate id": {"name: x\nsteps:\n  - {id: one, uses: test/echo, with: {value: x}}\n  - {id: one, uses: test/echo, with: {value: x}}\n",
			"used by an earlier step"},
		"bad id":         {"name: x\nsteps:\n  - {id: 'a b', uses: test/echo, with: {value: x}}\n", "id: use letters"},
		"unknown action": {"name: x\nsteps:\n  - {id: one, uses: test/nope}\n", `no such action`},
		"unknown with":   {"name: x\nsteps:\n  - {id: one, uses: test/echo, with: {value: x, colour: red}}\n", "has no input \"colour\""},
		"missing with":   {"name: x\nsteps:\n  - {id: one, uses: test/echo}\n", "with.value is required"},
		"undeclared input": {"name: x\nsteps:\n  - {id: one, uses: test/echo, with: {value: '${{ inputs.nope }}'}}\n",
			"isn't a declared input"},
		"later step": {"name: x\nsteps:\n  - {id: one, uses: test/echo, with: {value: '${{ steps.two.outputs.value }}'}}\n  - {id: two, uses: test/echo, with: {value: x}}\n",
			"no earlier step"},
		"own step": {"name: x\nsteps:\n  - {id: one, uses: test/echo, with: {value: '${{ steps.one.outputs.value }}'}}\n",
			"no earlier step"},
		"unknown output":           {"name: x\n" + step + "outputs:\n  o: {value: '${{ steps.one.outputs.nope }}'}\n", "has outputs [value]"},
		"bad expression":           {"name: x\nsteps:\n  - {id: one, uses: test/echo, with: {value: '${{ env.HOME }}'}}\n", "use ${{ inputs.NAME }}"},
		"unclosed":                 {"name: x\nsteps:\n  - {id: one, uses: test/echo, with: {value: '${{ inputs.a'}}\n", "unclosed"},
		"uses and run":             {"name: x\nsteps:\n  - {id: one, uses: test/echo, run: 'true', with: {value: x}}\n", "uses or run, not both"},
		"neither":                  {"name: x\nsteps:\n  - {id: one}\n", "set uses (an action) or run"},
		"run with with":            {"name: x\nsteps:\n  - {id: one, run: 'true', with: {value: x}}\n", "pass values to a script with env"},
		"uses with env":            {"name: x\nsteps:\n  - {id: one, uses: test/echo, with: {value: x}, env: {A: b}}\n", "env and outputs are for run steps"},
		"expression in run":        {"name: x\ninputs: {a: {}}\nsteps:\n  - {id: one, run: 'echo ${{ inputs.a }}'}\n", "isn't expanded in a script"},
		"bad env name":             {"name: x\nsteps:\n  - {id: one, run: 'true', env: {A-B: c}}\n", "env.A-B: use letters"},
		"reserved env":             {"name: x\nsteps:\n  - {id: one, run: 'true', env: {PATH: /tmp}}\n", "env.PATH: set by the engine"},
		"env ref":                  {"name: x\nsteps:\n  - {id: one, run: 'true', env: {A: '${{ inputs.nope }}'}}\n", "env.A: inputs.nope"},
		"duplicate output":         {"name: x\nsteps:\n  - {id: one, run: 'true', outputs: [a, a]}\n", `"a" is listed twice`},
		"bad output name":          {"name: x\nsteps:\n  - {id: one, run: 'true', outputs: ['a b']}\n", `outputs: "a b"`},
		"undeclared script output": {"name: x\nsteps:\n  - {id: one, run: 'true', outputs: [a]}\noutputs:\n  o: {value: '${{ steps.one.outputs.b }}'}\n", "has outputs [a]"},
		"bad timeout":              {"name: x\nsteps:\n  - {id: one, run: 'true', timeout: soon}\n", `timeout "soon"`},
		"long timeout":             {"name: x\nsteps:\n  - {id: one, run: 'true', timeout: 2h}\n", "up to 1h0m0s"},
		"bad cron":                 {"name: x\n" + step + "schedule:\n  - {cron: '61 * * * *'}\n", "schedule 1: cron"},
		"schedule missing input":   {"name: x\ninputs: {a: {required: true}}\n" + step + "schedule:\n  - {cron: '* * * * *'}\n", `schedule 1: invalid input: "a" is required`},
		"schedule unknown input":   {"name: x\n" + step + "schedule:\n  - {cron: '* * * * *', inputs: {b: c}}\n", `"b" isn't an input`},
		"schedule expression":      {"name: x\ninputs: {a: {}}\n" + step + "schedule:\n  - {cron: '* * * * *', inputs: {a: '${{ inputs.a }}'}}\n", "fixed values"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Parse([]byte(c.src), testRegistry(t))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want one containing %q", err, c.want)
			}
		})
	}
}

func TestParseReportsEveryProblem(t *testing.T) {
	_, err := Parse([]byte("name: x\nsteps:\n  - {id: one, uses: test/nope}\n  - {id: one, uses: test/echo}\n"), testRegistry(t))
	for _, want := range []string{"no such action", "used by an earlier step", "with.value is required"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want it to include %q", err, want)
		}
	}
}

func TestLoadNamesTheFile(t *testing.T) {
	fsys := fstest.MapFS{
		"good.yml": {Data: []byte(valid)},
		"bad.yml":  {Data: []byte("name: bad\nsteps: []\n")},
	}
	_, err := Load(fsys, testRegistry(t))
	if err == nil || !strings.Contains(err.Error(), "bad.yml: ") {
		t.Errorf("err = %v, want it to name bad.yml", err)
	}
}

func TestLoadRejectsYAMLExtension(t *testing.T) {
	_, err := Load(fstest.MapFS{"a.yml": {Data: []byte(valid)}, "b.yaml": {Data: []byte(valid)}}, testRegistry(t))
	if err == nil || !strings.Contains(err.Error(), "b.yaml: name workflow templates *.yml") {
		t.Errorf("err = %v, want b.yaml rejected", err)
	}
}

func TestLoadRejectsDuplicateNames(t *testing.T) {
	fsys := fstest.MapFS{"a.yml": {Data: []byte(valid)}, "b.yml": {Data: []byte(valid)}}
	_, err := Load(fsys, testRegistry(t))
	if err == nil || !strings.Contains(err.Error(), `"ok" is already defined in a.yml`) {
		t.Errorf("err = %v, want a duplicate-name error", err)
	}
}

func TestParseRunStepAndSchedule(t *testing.T) {
	d := mustParse(t, testRegistry(t), `
name: ok
inputs:
  a: {default: x}
steps:
  - id: script
    run: echo "v=$A" >> "$WORKFLOW_OUTPUT"
    env: {A: "${{ inputs.a }}"}
    outputs: [v]
    timeout: 5s
  - id: after
    uses: test/echo
    with: {value: "${{ steps.script.outputs.v }}"}
schedule:
  - cron: "*/5 * * * *"
`)
	if d.Steps[0].timeout != 5*time.Second || d.Steps[1].timeout != DefaultTimeout {
		t.Errorf("timeouts = %s, %s", d.Steps[0].timeout, d.Steps[1].timeout)
	}
	if !d.Schedule[0].cron.matches(at("2026-11-30 10:05")) || d.Schedule[0].cron.matches(at("2026-11-30 10:06")) {
		t.Errorf("schedule not parsed: %+v", d.Schedule[0])
	}
}
