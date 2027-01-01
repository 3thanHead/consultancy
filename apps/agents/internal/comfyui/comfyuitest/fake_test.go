package comfyuitest

import (
	"bytes"
	"context"
	"image/png"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"

	"github.com/3thanHead/consultancy/apps/agents/internal/comfyui"
)

const workflow = `{
  "description": "A test picture.",
  "inputs": {
    "prompt": {"type": "string", "targets": [{"node": "1", "input": "text"}]},
    "width": {"type": "integer", "default": 512, "targets": [{"node": "2", "input": "width"}]},
    "height": {"type": "integer", "default": 512, "targets": [{"node": "2", "input": "height"}]}
  },
  "output": "4",
  "graph": {
    "1": {"class_type": "CLIPTextEncode", "inputs": {"text": ""}},
    "2": {"class_type": "EmptyLatentImage", "inputs": {"width": 1024, "height": 1024}},
    "4": {"class_type": "PreviewImage", "inputs": {"images": ["2", 0]}}
  }
}`

func load(t *testing.T) (*comfyui.Workflow, map[string]any) {
	t.Helper()
	ws, err := comfyui.LoadWorkflows(fstest.MapFS{"test.json": {Data: []byte(workflow)}})
	if err != nil {
		t.Fatal(err)
	}
	w := ws["test"]
	values, err := w.Resolve(map[string]any{"prompt": "a red door", "width": int64(320), "height": int64(256)})
	if err != nil {
		t.Fatal(err)
	}
	return w, values
}

func size(t *testing.T, data []byte) (int, int) {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("not a PNG: %v", err)
	}
	return img.Bounds().Dx(), img.Bounds().Dy()
}

func TestFake(t *testing.T) {
	w, values := load(t)
	files, err := Fake{}.Run(context.Background(), w, values)
	if err != nil || len(files) != 1 || files[0].ContentType != "image/png" {
		t.Fatalf("got %+v, %v", files, err)
	}
	if x, y := size(t, files[0].Data); x != 320 || y != 256 {
		t.Errorf("size = %d×%d, want 320×256", x, y)
	}
}

// The real client runs a whole job on the fake server, as the agents
// service does in CI's Playwright runs.
func TestClientOnServer(t *testing.T) {
	srv := httptest.NewServer(Server())
	t.Cleanup(srv.Close)
	c, err := comfyui.NewClient(comfyui.ClientConfig{URL: srv.URL, PollInterval: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	w, values := load(t)
	files, err := c.Run(context.Background(), w, values)
	if err != nil || len(files) != 1 || files[0].ContentType != "image/png" {
		t.Fatalf("got %+v, %v", files, err)
	}
	if x, y := size(t, files[0].Data); x != 320 || y != 256 {
		t.Errorf("size = %d×%d, want the run's 320×256", x, y)
	}
}
