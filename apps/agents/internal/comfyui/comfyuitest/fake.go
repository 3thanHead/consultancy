// Package comfyuitest has fakes of ComfyUI for tests, never for running the
// service: the agents always run on a real ComfyUI with its models in place.
// Fake is a comfyui.Runner for unit tests; Server plays ComfyUI's HTTP API
// for the Playwright runs in CI, which have no GPU (fakecomfyui starts it).
package comfyuitest

import (
	"bytes"
	"context"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"sort"

	"github.com/3thanHead/consultancy/apps/agents/internal/comfyui"
)

// maxSide caps the fakes' pictures, whatever size a run asks for.
const maxSide = 2048

// Fake is a comfyui.Runner for unit tests: it returns one PNG, a gradient
// whose colours come from the run's values, at the run's width and height
// (512 each if the workflow has none). It checks the graph can be filled.
type Fake struct{}

// Run implements comfyui.Runner.
func (Fake) Run(ctx context.Context, w *comfyui.Workflow, values map[string]any) ([]comfyui.File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	_ = w.Fill(values)
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var seed bytes.Buffer
	for _, k := range keys {
		fmt.Fprintf(&seed, "%s=%v;", k, values[k])
	}
	data, err := Picture(side(values["width"]), side(values["height"]), seed.String())
	if err != nil {
		return nil, err
	}
	return []comfyui.File{{Name: "fake_00001_.png", ContentType: "image/png", Data: data}}, nil
}

// Picture is a PNG of the given size, a gradient whose colours come from
// seed.
func Picture(width, height int, seed string) ([]byte, error) {
	h := fnv.New32a()
	h.Write([]byte(seed))
	sum := h.Sum32()
	from := color.RGBA{uint8(sum), uint8(sum >> 8), uint8(sum >> 16), 255}
	to := color.RGBA{255 - from.R, 255 - from.G, 255 - from.B, 255}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			t := float64(x+y) / float64(width+height)
			img.Set(x, y, color.RGBA{mix(from.R, to.R, t), mix(from.G, to.G, t), mix(from.B, to.B, t), 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// side reads a width or height, from a run's values (int64) or a graph
// sent as JSON (float64), as 512 if there is none.
func side(v any) int {
	var n int64
	switch x := v.(type) {
	case int64:
		n = x
	case float64:
		n = int64(x)
	}
	if n <= 0 {
		return 512
	}
	return int(min(n, maxSide))
}

func mix(a, b uint8, t float64) uint8 { return uint8(float64(a)*(1-t) + float64(b)*t) }
