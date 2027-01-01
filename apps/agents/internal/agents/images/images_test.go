package images

import (
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
	"github.com/3thanHead/consultancy/apps/agents/internal/comfyui"
	"github.com/3thanHead/consultancy/apps/agents/internal/comfyui/comfyuitest"
	"github.com/3thanHead/consultancy/packages/go/storage"
)

// recorder runs the fake and records what it was asked.
type recorder struct {
	calls  int
	values map[string]any
	use    string
	err    error
	files  []comfyui.File
}

func (r *recorder) Run(ctx context.Context, w *comfyui.Workflow, values map[string]any) ([]comfyui.File, error) {
	r.calls++
	r.values, r.use = values, w.Use
	if r.err != nil {
		return nil, r.err
	}
	if r.files != nil {
		return r.files, nil
	}
	return comfyuitest.Fake{}.Run(ctx, w, values)
}

func newAgent(t *testing.T, comfy comfyui.Runner) (*Agent, *storage.Local) {
	t.Helper()
	store, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	a, err := New(Config{ComfyUI: comfy, Store: store, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	return a, store
}

func runAgent(t *testing.T, a *Agent, input string) (Output, error) {
	t.Helper()
	out, err := a.Run(context.Background(), json.RawMessage(input))
	if err != nil {
		return Output{}, err
	}
	return out.(Output), nil
}

func TestEmbeddedWorkflowsLoad(t *testing.T) {
	ws, err := Workflows()
	if err != nil {
		t.Fatal(err)
	}
	w := ws[DefaultUse]
	if w == nil {
		t.Fatalf("no %s workflow in %v", DefaultUse, ws)
	}
	for _, name := range []string{"prompt", "width", "height", "seed"} {
		if _, ok := w.Inputs[name]; !ok {
			t.Errorf("%s has no %s input", DefaultUse, name)
		}
	}
}

func TestMakesAndKeepsAPicture(t *testing.T) {
	rec := &recorder{}
	a, store := newAgent(t, rec)
	out, err := runAgent(t, a, `{"prompt": "  A tidy workshop,\n warm light, no text ", "width": 768, "height": 512, "seed": 42}`)
	if err != nil {
		t.Fatal(err)
	}
	if rec.use != DefaultUse || rec.values["prompt"] != "A tidy workshop, warm light, no text" || rec.values["width"] != int64(768) || rec.values["seed"] != int64(42) {
		t.Errorf("ComfyUI got %s %v", rec.use, rec.values)
	}
	if len(out.Images) != 1 || out.Seed == nil || *out.Seed != 42 || out.Use != DefaultUse {
		t.Fatalf("output = %+v", out)
	}
	img := out.Images[0]
	if !strings.HasPrefix(img.Key, "images/2027/01/02/") || !strings.HasSuffix(img.Key, ".png") {
		t.Errorf("key = %s", img.Key)
	}
	if !img.AIGenerated || img.Review != ReviewPending || img.Width != 768 || img.Height != 512 || img.ContentType != "image/png" {
		t.Errorf("image = %+v", img)
	}
	if !strings.Contains(out.Summary, "768×512") || !strings.Contains(out.Summary, "seed 42") || !strings.Contains(out.Summary, "AI-generated") {
		t.Errorf("summary = %q", out.Summary)
	}

	body, obj, err := store.Get(context.Background(), img.Key)
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	if _, err := png.Decode(body); err != nil {
		t.Errorf("stored file isn't a PNG: %v", err)
	}
	want := map[string]string{"ai_generated": "true", "review": "pending", "agent": "images", "use": DefaultUse, "seed": "42", "prompt": "A tidy workshop, warm light, no text", "width": "768", "height": "512"}
	for k, v := range want {
		if obj.Metadata[k] != v {
			t.Errorf("metadata %s = %q, want %q", k, obj.Metadata[k], v)
		}
	}
}

func TestPicksASeed(t *testing.T) {
	rec := &recorder{}
	a, _ := newAgent(t, rec)
	out, err := runAgent(t, a, `{"prompt": "a red door"}`)
	if err != nil {
		t.Fatal(err)
	}
	seed, ok := rec.values["seed"].(int64)
	if !ok || out.Seed == nil || *out.Seed != seed || seed < 0 || seed > maxSeed {
		t.Errorf("seed = %v, output %v", rec.values["seed"], out.Seed)
	}
	if rec.values["width"] != int64(1024) || rec.values["height"] != int64(1024) {
		t.Errorf("size = %v×%v, want the use's default", rec.values["width"], rec.values["height"])
	}
}

func TestRefusesBadInputBeforeComfyUI(t *testing.T) {
	cases := map[string]string{
		"no prompt":       `{}`,
		"blank prompt":    `{"prompt": "   "}`,
		"long prompt":     `{"prompt": "` + strings.Repeat("a", maxPrompt+1) + `"}`,
		"control char":    `{"prompt": "a\u0000b"}`,
		"unknown use":     `{"prompt": "a", "use": "skit-builder"}`,
		"unknown field":   `{"prompt": "a", "style": "flat"}`,
		"too small":       `{"prompt": "a", "width": 64}`,
		"too big":         `{"prompt": "a", "height": 4096}`,
		"not multiple 16": `{"prompt": "a", "width": 1000}`,
		"negative seed":   `{"prompt": "a", "seed": -1}`,
		"huge seed":       `{"prompt": "a", "seed": 9007199254740992}`,
		"not an object":   `"a red door"`,
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			rec := &recorder{}
			a, _ := newAgent(t, rec)
			_, err := runAgent(t, a, input)
			var inputErr *agentkit.InputError
			if !errors.As(err, &inputErr) {
				t.Errorf("err = %v, want an input error", err)
			}
			if rec.calls != 0 {
				t.Error("ComfyUI was called")
			}
		})
	}
}

func TestComfyUIErrorsComeBack(t *testing.T) {
	a, store := newAgent(t, &recorder{err: errors.New("ComfyUI failed: node 107 (KSampler): CUDA out of memory")})
	if _, err := runAgent(t, a, `{"prompt": "a red door"}`); err == nil || !strings.Contains(err.Error(), "CUDA") {
		t.Errorf("err = %v", err)
	}
	if objs, _ := store.List(context.Background(), ""); len(objs) != 0 {
		t.Errorf("kept %v after a failed run", objs)
	}
}

func TestRefusesFilesThatArentPictures(t *testing.T) {
	a, _ := newAgent(t, &recorder{files: []comfyui.File{{Name: "clip.mp4", ContentType: "video/mp4", Data: []byte("x")}}})
	if _, err := runAgent(t, a, `{"prompt": "a red door"}`); err == nil || !strings.Contains(err.Error(), "video/mp4") {
		t.Errorf("err = %v, want the file type refused", err)
	}
}

func TestInfo(t *testing.T) {
	a, _ := newAgent(t, &recorder{})
	info := a.Info()
	if info.Name != "images" || !strings.Contains(info.Description, DefaultUse) {
		t.Errorf("info = %+v", info)
	}
	use := info.Input.Properties["use"]
	if len(use.Enum) == 0 || use.Enum[0] != DefaultUse || string(use.Default) != `"text-to-image"` {
		t.Errorf("use = %+v, want the uses as an enum, text-to-image by default", use)
	}
	if len(info.Input.Required) != 1 || info.Input.Required[0] != "prompt" {
		t.Errorf("required = %v", info.Input.Required)
	}
}

func TestNewRefusesAUseWithNoPrompt(t *testing.T) {
	ws, err := Workflows()
	if err != nil {
		t.Fatal(err)
	}
	w := *ws[DefaultUse]
	w.Inputs = map[string]comfyui.Input{"width": w.Inputs["width"]}
	store, _ := storage.NewLocal(t.TempDir())
	if _, err := New(Config{ComfyUI: comfyuitest.Fake{}, Store: store, Workflows: map[string]*comfyui.Workflow{"bad": &w}}); err == nil {
		t.Error("New took a use with no prompt input")
	}
}

func TestAFailedRunKeepsNoPictures(t *testing.T) {
	w, err := Workflows()
	if err != nil {
		t.Fatal(err)
	}
	v, err := w[DefaultUse].Resolve(map[string]any{"prompt": "a", "seed": int64(1), "width": int64(256), "height": int64(256)})
	if err != nil {
		t.Fatal(err)
	}
	pictures, err := comfyuitest.Fake{}.Run(context.Background(), w[DefaultUse], v)
	if err != nil {
		t.Fatal(err)
	}
	// The first file is kept, then the second can't be.
	files := append(pictures, comfyui.File{Name: "clip.mp4", ContentType: "video/mp4", Data: []byte("x")})
	a, store := newAgent(t, &recorder{files: files})
	if _, err := runAgent(t, a, `{"prompt": "a red door"}`); err == nil {
		t.Fatal("the run worked")
	}
	if objs, _ := store.List(context.Background(), ""); len(objs) != 0 {
		t.Errorf("kept %v after a failed run", objs)
	}
}
