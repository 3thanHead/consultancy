// Package images is the image agent: staff write a prompt and pick a use,
// and it makes the picture with that use's ComfyUI workflow (FLUX 3 Image
// Klein on the home lab) and keeps it in storage, marked AI-generated, for
// review with its post. No model writes the prompt, so it's a workflow in
// Go with no model call. Each use is a file in workflows/; adding a file
// adds a use (the comfyui skill).
package images

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg" // DecodeConfig reads JPEG sizes
	_ "image/png"  // and PNG sizes
	"io/fs"
	mrand "math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
	"github.com/3thanHead/consultancy/apps/agents/internal/comfyui"
	"github.com/3thanHead/consultancy/packages/go/storage"
)

const (
	// Name is the agent's name.
	Name = "images"
	// DefaultUse is the use a run gets when it names none.
	DefaultUse = "text-to-image"
	// maxPrompt caps a prompt, in bytes: it's kept in the image's metadata,
	// whose values are at most 1024 bytes.
	maxPrompt = 1000
	// maxSeed is the largest seed a browser can send exactly (2^53 - 1).
	maxSeed = 1<<53 - 1
	// Prefix is where the agent keeps its images in storage.
	Prefix = "images/"
	// ReviewPending marks an image nobody has approved yet; the post review
	// queue (#331) approves it with its post.
	ReviewPending = "pending"
)

// The workflows this agent runs, one file per use.
//
//go:embed workflows/*.json
var workflowFiles embed.FS

// Workflows are the uses in workflows/, by name.
func Workflows() (map[string]*comfyui.Workflow, error) {
	sub, err := fs.Sub(workflowFiles, "workflows")
	if err != nil {
		return nil, err
	}
	return comfyui.LoadWorkflows(sub)
}

// Config is what the agent is built from.
type Config struct {
	// ComfyUI runs the workflows: a comfyui.Client (comfyuitest.Fake in tests).
	ComfyUI comfyui.Runner
	// Store keeps the images.
	Store storage.Store
	// Workflows are the uses (Workflows() if nil).
	Workflows map[string]*comfyui.Workflow
	// Now tells the time (time.Now if nil).
	Now func() time.Time
}

// Agent is the image agent.
type Agent struct {
	comfy     comfyui.Runner
	store     storage.Store
	workflows map[string]*comfyui.Workflow
	now       func() time.Time
	info      agentkit.Info
}

// Input is a run's input.
type Input struct {
	Prompt string `json:"prompt" jsonschema:"What the picture shows, in plain words: the subject, the setting, the style and the colours. Say \"no text\" to keep words out of it."`
	Use    string `json:"use,omitempty" jsonschema:"Which ComfyUI workflow makes it."`
	Width  *int64 `json:"width,omitempty" jsonschema:"Width in pixels, a multiple of 16. The use's default if left out."`
	Height *int64 `json:"height,omitempty" jsonschema:"Height in pixels, a multiple of 16. The use's default if left out."`
	Seed   *int64 `json:"seed,omitempty" jsonschema:"The same seed, prompt and size make the same picture again. Random if left out."`
}

// Output is a run's output.
type Output struct {
	// Summary says what was made, for staff.
	Summary string `json:"summary"`
	Use     string `json:"use"`
	// Seed is the seed used, so the picture can be made again.
	Seed   *int64  `json:"seed,omitempty"`
	Images []Image `json:"images"`
}

// Image is one stored picture.
type Image struct {
	// Key is where it is in storage; the agents service serves it at
	// /v1/agents/files/{key}.
	Key         string `json:"key"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	Width       int    `json:"width,omitempty"`
	Height      int    `json:"height,omitempty"`
	AIGenerated bool   `json:"ai_generated"`
	// Review is "pending" until the picture is approved with its post.
	Review string `json:"review"`
}

// New builds the image agent.
func New(cfg Config) (*Agent, error) {
	if cfg.ComfyUI == nil || cfg.Store == nil {
		return nil, fmt.Errorf("images: needs ComfyUI and a store")
	}
	a := &Agent{comfy: cfg.ComfyUI, store: cfg.Store, workflows: cfg.Workflows, now: cfg.Now}
	if a.workflows == nil {
		w, err := Workflows()
		if err != nil {
			return nil, err
		}
		a.workflows = w
	}
	if a.now == nil {
		a.now = time.Now
	}
	uses := a.uses()
	for _, use := range uses {
		if _, ok := a.workflows[use].Inputs["prompt"]; !ok {
			return nil, fmt.Errorf("images: use %s has no prompt input", use)
		}
	}
	a.info = agentkit.Info{
		Name:        Name,
		Description: "Makes a picture for a social post from your prompt, with a ComfyUI workflow on the home lab, and keeps it for review with its post. Uses: " + a.describeUses(),
		Input:       inputSchema(uses),
	}
	return a, nil
}

func (a *Agent) uses() []string {
	uses := make([]string, 0, len(a.workflows))
	for use := range a.workflows {
		uses = append(uses, use)
	}
	slices.Sort(uses)
	return uses
}

func (a *Agent) describeUses() string {
	var parts []string
	for _, use := range a.uses() {
		parts = append(parts, use+": "+strings.TrimSpace(a.workflows[use].Description))
	}
	return strings.Join(parts, " ")
}

// inputSchema describes Input, with the uses there are.
func inputSchema(uses []string) *jsonschema.Schema {
	s := agentkit.InputSchema[Input]("prompt")
	s.Properties["prompt"].MinLength = jsonschema.Ptr(1)
	s.Properties["prompt"].MaxLength = jsonschema.Ptr(maxPrompt)
	use := s.Properties["use"]
	for _, u := range uses {
		use.Enum = append(use.Enum, u)
	}
	if slices.Contains(uses, DefaultUse) {
		use.Default = json.RawMessage(strconv.Quote(DefaultUse))
	}
	for _, side := range []string{"width", "height"} {
		s.Properties[side].Minimum = jsonschema.Ptr(256.0)
		s.Properties[side].Maximum = jsonschema.Ptr(2048.0)
		s.Properties[side].MultipleOf = jsonschema.Ptr(16.0)
	}
	s.Properties["seed"].Minimum = jsonschema.Ptr(0.0)
	s.Properties["seed"].Maximum = jsonschema.Ptr(float64(maxSeed))
	agentkit.Advanced(s, "width", "height", "seed")
	return s
}

// Info implements agentkit.Agent.
func (a *Agent) Info() agentkit.Info { return a.info }

// run is one checked run.
type run struct {
	workflow *comfyui.Workflow
	values   map[string]any
	seed     *int64
}

// parseInput checks the input and the chosen use's limits, before ComfyUI
// is called.
func (a *Agent) parseInput(raw json.RawMessage) (run, error) {
	var in Input
	if err := agentkit.DecodeInput(raw, &in, `{"prompt": "...", "use": "text-to-image"}`); err != nil {
		return run{}, err
	}
	// One line: metadata can't hold line breaks, and prompts don't need them.
	prompt := strings.Join(strings.Fields(in.Prompt), " ")
	if prompt == "" || len(prompt) > maxPrompt {
		return run{}, agentkit.Invalid("prompt must be 1 to %d characters", maxPrompt)
	}
	if strings.IndexFunc(prompt, unicode.IsControl) >= 0 {
		return run{}, agentkit.Invalid("prompt can't hold control characters")
	}
	use := strings.TrimSpace(in.Use)
	if use == "" {
		use = DefaultUse
	}
	w, ok := a.workflows[use]
	if !ok {
		return run{}, agentkit.Invalid("use %q doesn't exist: use one of %s", use, strings.Join(a.uses(), ", "))
	}
	values := map[string]any{"prompt": prompt}
	if in.Width != nil {
		values["width"] = *in.Width
	}
	if in.Height != nil {
		values["height"] = *in.Height
	}
	r := run{workflow: w}
	if _, hasSeed := w.Inputs["seed"]; hasSeed {
		seed := mrand.Int64N(maxSeed + 1)
		if in.Seed != nil {
			seed = *in.Seed
		}
		if seed < 0 || seed > maxSeed {
			return run{}, agentkit.Invalid("seed must be 0 to %d", int64(maxSeed))
		}
		values["seed"] = seed
		r.seed = &seed
	} else if in.Seed != nil {
		return run{}, agentkit.Invalid("use %s has no seed", use)
	}
	resolved, err := w.Resolve(values)
	if err != nil {
		return run{}, agentkit.Invalid("%s", err.Error())
	}
	r.values = resolved
	return r, nil
}

// Run implements agentkit.Agent.
func (a *Agent) Run(ctx context.Context, input json.RawMessage) (any, error) {
	r, err := a.parseInput(input)
	if err != nil {
		return nil, err
	}
	start := a.now()
	files, err := a.comfy.Run(ctx, r.workflow, r.values)
	if err != nil {
		return nil, err
	}
	took := a.now().Sub(start).Round(time.Second)

	out := Output{Use: r.workflow.Use, Seed: r.seed}
	for _, f := range files {
		img, err := a.keep(ctx, r, f)
		if err != nil {
			a.forget(out.Images)
			return nil, err
		}
		out.Images = append(out.Images, img)
	}
	out.Summary = summary(out, took)
	return out, nil
}

// keep stores one file, marked AI-generated and pending review.
func (a *Agent) keep(ctx context.Context, r run, f comfyui.File) (Image, error) {
	ext, ok := extensions[f.ContentType]
	if !ok {
		return Image{}, fmt.Errorf("ComfyUI made a %s file (%s); the image agent keeps only PNG, JPEG and WebP", f.ContentType, f.Name)
	}
	id := make([]byte, 8)
	if _, err := rand.Read(id); err != nil {
		return Image{}, err
	}
	key := Prefix + a.now().UTC().Format("2006/01/02/") + hex.EncodeToString(id) + ext
	md := map[string]string{
		"ai_generated": "true",
		"review":       ReviewPending,
		"agent":        Name,
		"use":          r.workflow.Use,
		"prompt":       r.values["prompt"].(string),
	}
	if r.seed != nil {
		md["seed"] = strconv.FormatInt(*r.seed, 10)
	}
	img := Image{ContentType: f.ContentType, AIGenerated: true, Review: ReviewPending}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(f.Data)); err == nil {
		img.Width, img.Height = cfg.Width, cfg.Height
		md["width"], md["height"] = strconv.Itoa(cfg.Width), strconv.Itoa(cfg.Height)
	}
	obj, err := a.store.Put(ctx, key, bytes.NewReader(f.Data), storage.PutOptions{ContentType: f.ContentType, Metadata: md})
	if err != nil {
		return Image{}, fmt.Errorf("keeping the image: %w", err)
	}
	img.Key, img.Size = obj.Key, obj.Size
	return img, nil
}

// forget deletes pictures a failed run already kept, so none waits for
// review without a run that made it. It uses its own short deadline, since
// the run's may have passed.
func (a *Agent) forget(images []Image) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, img := range images {
		_ = a.store.Delete(ctx, img.Key)
	}
}

var extensions = map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/webp": ".webp"}

func summary(out Output, took time.Duration) string {
	var b strings.Builder
	if len(out.Images) == 1 {
		b.WriteString("Made a")
		if img := out.Images[0]; img.Width > 0 {
			fmt.Fprintf(&b, " %d×%d", img.Width, img.Height)
		}
		b.WriteString(" picture")
	} else {
		fmt.Fprintf(&b, "Made %d pictures", len(out.Images))
	}
	fmt.Fprintf(&b, " with %s", out.Use)
	if out.Seed != nil {
		fmt.Fprintf(&b, " (seed %d)", *out.Seed)
	}
	fmt.Fprintf(&b, " in %s. It's marked AI-generated and waits for review with its post.", took)
	return b.String()
}
