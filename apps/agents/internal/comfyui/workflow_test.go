package comfyui

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
)

const goodWorkflow = `{
  "description": "A test picture.",
  "inputs": {
    "prompt": {"type": "string", "max_length": 20, "targets": [{"node": "1", "input": "text"}]},
    "width": {"type": "integer", "default": 512, "min": 256, "max": 1024, "multiple_of": 16,
              "targets": [{"node": "2", "input": "width"}, {"node": "3", "input": "width"}]},
    "seed": {"type": "integer", "min": 0, "targets": [{"node": "3", "input": "seed"}]}
  },
  "output": "4",
  "graph": {
    "1": {"class_type": "CLIPTextEncode", "inputs": {"text": ""}},
    "2": {"class_type": "EmptyLatentImage", "inputs": {"width": 1024, "height": 1024}},
    "3": {"class_type": "KSampler", "inputs": {"seed": 0, "width": 1024, "cfg": 1.5}},
    "4": {"class_type": "PreviewImage", "inputs": {"images": ["3", 0]}}
  }
}`

func load(t *testing.T, files map[string]string) (map[string]*Workflow, error) {
	t.Helper()
	fsys := fstest.MapFS{}
	for name, body := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(body)}
	}
	return LoadWorkflows(fsys)
}

func mustLoad(t *testing.T) *Workflow {
	t.Helper()
	ws, err := load(t, map[string]string{"test-image.json": goodWorkflow, "notes.txt": "not a workflow"})
	if err != nil {
		t.Fatal(err)
	}
	if len(ws) != 1 || ws["test-image"] == nil || ws["test-image"].Use != "test-image" {
		t.Fatalf("got %v, want one use, test-image", ws)
	}
	return ws["test-image"]
}

func TestLoadWorkflows(t *testing.T) {
	w := mustLoad(t)
	if got := strings.Join(w.InputNames(), ","); got != "prompt,seed,width" {
		t.Errorf("inputs = %s", got)
	}
}

func TestLoadWorkflowsRefusesBrokenFiles(t *testing.T) {
	cases := map[string]struct{ name, body, want string }{
		"no files":          {"", "", "no workflow files"},
		"bad name":          {"Text_Image.json", goodWorkflow, "lower case"},
		"not JSON":          {"a.json", "{", "unexpected EOF"},
		"unknown field":     {"a.json", strings.Replace(goodWorkflow, `"output"`, `"outptu": "4", "output"`, 1), "unknown field"},
		"no description":    {"a.json", strings.Replace(goodWorkflow, `"A test picture."`, `""`, 1), "no description"},
		"missing output":    {"a.json", strings.Replace(goodWorkflow, `"output": "4"`, `"output": "9"`, 1), `output node "9"`},
		"missing node":      {"a.json", strings.Replace(goodWorkflow, `{"node": "1", "input": "text"}`, `{"node": "7", "input": "text"}`, 1), `node "7" isn't in the graph`},
		"missing input":     {"a.json", strings.Replace(goodWorkflow, `{"node": "1", "input": "text"}`, `{"node": "1", "input": "txt"}`, 1), `has no input "txt"`},
		"bad type":          {"a.json", strings.Replace(goodWorkflow, `"type": "string"`, `"type": "float"`, 1), "string or integer"},
		"default off limit": {"a.json", strings.Replace(goodWorkflow, `"default": 512`, `"default": 500`, 1), "multiple of 16"},
		"UI format":         {"a.json", strings.Replace(goodWorkflow, `"class_type": "PreviewImage", `, ``, 1), "API format"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{}
			if c.name != "" {
				files[c.name] = c.body
			}
			_, err := load(t, files)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want it to say %q", err, c.want)
			}
		})
	}
}

func TestResolve(t *testing.T) {
	w := mustLoad(t)
	got, err := w.Resolve(map[string]any{"prompt": "a red door", "seed": int64(7)})
	if err != nil {
		t.Fatal(err)
	}
	if got["width"] != int64(512) || got["seed"] != int64(7) || got["prompt"] != "a red door" {
		t.Errorf("got %v, want the default width and the given values", got)
	}

	refused := map[string]map[string]any{
		"unknown input":    {"prompt": "x", "seed": int64(1), "height": int64(512)},
		"missing seed":     {"prompt": "x"},
		"missing prompt":   {"seed": int64(1)},
		"too long":         {"prompt": strings.Repeat("x", 21), "seed": int64(1)},
		"under min":        {"prompt": "x", "seed": int64(1), "width": int64(128)},
		"over max":         {"prompt": "x", "seed": int64(1), "width": int64(2048)},
		"not a multiple":   {"prompt": "x", "seed": int64(1), "width": int64(520)},
		"negative seed":    {"prompt": "x", "seed": int64(-1)},
		"text for integer": {"prompt": "x", "seed": "one"},
		"number for text":  {"prompt": 5, "seed": int64(1)},
	}
	for name, values := range refused {
		if _, err := w.Resolve(values); err == nil {
			t.Errorf("%s: Resolve(%v) worked, want an error", name, values)
		}
	}
}

func TestFill(t *testing.T) {
	w := mustLoad(t)
	values, err := w.Resolve(map[string]any{"prompt": "a red door", "seed": int64(7), "width": int64(768)})
	if err != nil {
		t.Fatal(err)
	}
	g := w.Fill(values)
	if g["1"].Inputs["text"] != "a red door" || g["2"].Inputs["width"] != int64(768) || g["3"].Inputs["width"] != int64(768) || g["3"].Inputs["seed"] != int64(7) {
		t.Errorf("filled graph = %v", g)
	}
	if w.Graph["1"].Inputs["text"] != "" {
		t.Error("Fill changed the workflow itself")
	}
	// Numbers the run doesn't set go back to ComfyUI as they were.
	data, err := json.Marshal(g["3"].Inputs)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"cfg":1.5`) {
		t.Errorf("node 3 = %s, want cfg kept as 1.5", data)
	}
}
