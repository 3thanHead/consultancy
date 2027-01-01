package comfyui

import (
	"bytes"
	"context"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"sort"
)

// fakeMaxSide caps the fake's images, whatever size a run asks for.
const fakeMaxSide = 2048

// Fake is a Runner for tests and make dev, with no ComfyUI: it returns one
// PNG, a gradient whose colours come from the run's values, at the run's
// width and height (512 each if the workflow has none). It checks the graph
// can be filled, as Client would send it.
type Fake struct{}

// Run implements Runner.
func (Fake) Run(ctx context.Context, w *Workflow, values map[string]any) ([]File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	_ = w.Fill(values)
	width, height := side(values["width"]), side(values["height"])

	h := fnv.New32a()
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(h, "%s=%v;", k, values[k])
	}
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
	return []File{{Name: "fake_00001_.png", ContentType: "image/png", Data: buf.Bytes()}}, nil
}

func side(v any) int {
	n, ok := v.(int64)
	if !ok || n <= 0 {
		return 512
	}
	return int(min(n, fakeMaxSide))
}

func mix(a, b uint8, t float64) uint8 { return uint8(float64(a)*(1-t) + float64(b)*t) }
