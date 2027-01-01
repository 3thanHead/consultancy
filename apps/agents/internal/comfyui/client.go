package comfyui

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

const (
	// DefaultURL is ComfyUI on this machine, as the comfyui skill runs it.
	DefaultURL = "http://127.0.0.1:8188"
	// DefaultTimeout bounds one job, queue wait included: a FLUX image
	// takes about 30 s warm and 50 s with the model loading.
	DefaultTimeout = 5 * time.Minute
	// maxFile caps one output file.
	maxFile = 64 << 20
	// maxFiles caps the files one job returns.
	maxFiles = 8
	// maxReply caps a JSON reply from ComfyUI.
	maxReply = 4 << 20
)

// File is one file a job made.
type File struct {
	Name        string
	ContentType string
	Data        []byte
}

// Runner runs a workflow with a run's values (from Workflow.Resolve) and
// returns the files its output node made. Client runs it on ComfyUI;
// comfyuitest.Fake stands in for it in unit tests.
type Runner interface {
	Run(ctx context.Context, w *Workflow, values map[string]any) ([]File, error)
}

// ClientConfig configures a Client.
type ClientConfig struct {
	// URL is the ComfyUI server (DefaultURL if empty).
	URL string
	// Timeout bounds one job, queue wait included (DefaultTimeout if 0).
	Timeout time.Duration
	// PollInterval is how often the job's history is checked (1 s if 0).
	PollInterval time.Duration
	// HTTPClient sends the requests (one with a 2-minute timeout if nil).
	HTTPClient *http.Client
}

// Client runs workflows on a ComfyUI server through its HTTP API: it queues
// the graph (POST /prompt), waits for the job in its history (GET
// /history/{id}) and downloads each output file (GET /view).
type Client struct {
	base     *url.URL
	timeout  time.Duration
	interval time.Duration
	http     *http.Client
}

// NewClient returns a Client for the server in cfg.
func NewClient(cfg ClientConfig) (*Client, error) {
	if cfg.URL == "" {
		cfg.URL = DefaultURL
	}
	base, err := url.Parse(strings.TrimRight(cfg.URL, "/"))
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return nil, fmt.Errorf("ComfyUI URL %q: want http(s)://host:port", cfg.URL)
	}
	c := &Client{base: base, timeout: cfg.Timeout, interval: cfg.PollInterval, http: cfg.HTTPClient}
	if c.timeout <= 0 {
		c.timeout = DefaultTimeout
	}
	if c.interval <= 0 {
		c.interval = time.Second
	}
	if c.http == nil {
		c.http = &http.Client{Timeout: 2 * time.Minute}
	}
	return c, nil
}

// Run implements Runner. If ctx ends while the job is still queued, the job
// is taken off ComfyUI's queue; one already running finishes on its own.
func (c *Client) Run(ctx context.Context, w *Workflow, values map[string]any) ([]File, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	id, err := c.queue(ctx, w.Fill(values))
	if err != nil {
		return nil, err
	}
	outputs, err := c.wait(ctx, id)
	if err != nil {
		if ctx.Err() != nil {
			c.dequeue(id)
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return nil, fmt.Errorf("ComfyUI didn't finish %s within %s", w.Use, c.timeout)
			}
		}
		return nil, err
	}
	refs := outputs[w.Output].files()
	if len(refs) == 0 {
		return nil, fmt.Errorf("ComfyUI's output node %s made no files", w.Output)
	}
	if len(refs) > maxFiles {
		return nil, fmt.Errorf("ComfyUI made %d files; at most %d are kept", len(refs), maxFiles)
	}
	files := make([]File, 0, len(refs))
	for _, ref := range refs {
		f, err := c.download(ctx, ref)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, nil
}

// queue sends the graph and returns the job's id.
func (c *Client) queue(ctx context.Context, graph map[string]Node) (string, error) {
	clientID := make([]byte, 8)
	_, _ = rand.Read(clientID)
	body, err := json.Marshal(map[string]any{"prompt": graph, "client_id": hex.EncodeToString(clientID)})
	if err != nil {
		return "", err
	}
	var reply struct {
		PromptID   string                `json:"prompt_id"`
		Error      *promptError          `json:"error"`
		NodeErrors map[string]nodeErrors `json:"node_errors"`
	}
	status, err := c.do(ctx, http.MethodPost, "/prompt", nil, body, &reply)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK || reply.PromptID == "" {
		reason := refusal(reply.Error, reply.NodeErrors)
		if strings.Contains(strings.ToLower(reason), "not in list") {
			// A loader was given a file ComfyUI doesn't have.
			reason += " (a model file is missing from ~/ComfyUI/models: install it with the comfyui skill)"
		}
		return "", fmt.Errorf("ComfyUI refused the workflow (HTTP %d): %s", status, reason)
	}
	return reply.PromptID, nil
}

type promptError struct {
	Message string `json:"message"`
	Details string `json:"details"`
}

type nodeErrors struct {
	ClassType string        `json:"class_type"`
	Errors    []promptError `json:"errors"`
}

// refusal says why ComfyUI refused a graph, such as a model file it
// doesn't have.
func refusal(e *promptError, nodes map[string]nodeErrors) string {
	var parts []string
	if e != nil && e.Message != "" {
		parts = append(parts, e.Message)
	}
	for id, n := range nodes {
		for _, ne := range n.Errors {
			parts = append(parts, fmt.Sprintf("node %s (%s): %s %s", id, n.ClassType, ne.Message, ne.Details))
		}
	}
	if len(parts) == 0 {
		return "no reason given"
	}
	return strings.TrimSpace(strings.Join(parts, "; "))
}

type history struct {
	Outputs map[string]output `json:"outputs"`
	Status  struct {
		StatusStr string              `json:"status_str"`
		Completed bool                `json:"completed"`
		Messages  [][]json.RawMessage `json:"messages"`
	} `json:"status"`
}

type output struct {
	Images []fileRef `json:"images"`
	// Videos and animated images come as "gifs" from some nodes.
	Gifs []fileRef `json:"gifs"`
}

func (o output) files() []fileRef {
	all := make([]fileRef, 0, len(o.Images)+len(o.Gifs))
	return append(append(all, o.Images...), o.Gifs...)
}

type fileRef struct {
	Filename  string `json:"filename"`
	Subfolder string `json:"subfolder"`
	Type      string `json:"type"`
	Format    string `json:"format"`
}

// wait polls the job's history until it finishes, and returns its outputs.
func (c *Client) wait(ctx context.Context, id string) (map[string]output, error) {
	tick := time.NewTicker(c.interval)
	defer tick.Stop()
	for {
		var all map[string]history
		status, err := c.do(ctx, http.MethodGet, "/history/"+url.PathEscape(id), nil, nil, &all)
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK {
			return nil, fmt.Errorf("ComfyUI history: HTTP %d", status)
		}
		if h, ok := all[id]; ok {
			switch h.Status.StatusStr {
			case "success":
				return h.Outputs, nil
			case "error":
				return nil, fmt.Errorf("ComfyUI failed: %s", failure(h.Status.Messages))
			}
			if h.Status.Completed {
				return h.Outputs, nil
			}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-tick.C:
		}
	}
}

// failure reads why a job failed from its history messages, such as
// ["execution_error", {"node_id": "107", "exception_message": "..."}].
func failure(messages [][]json.RawMessage) string {
	for _, m := range messages {
		if len(m) != 2 {
			continue
		}
		var kind string
		if json.Unmarshal(m[0], &kind) != nil || (kind != "execution_error" && kind != "execution_interrupted") {
			continue
		}
		var e struct {
			NodeID    string `json:"node_id"`
			NodeType  string `json:"node_type"`
			Exception string `json:"exception_message"`
		}
		_ = json.Unmarshal(m[1], &e)
		if kind == "execution_interrupted" {
			return "the job was interrupted"
		}
		return fmt.Sprintf("node %s (%s): %s", e.NodeID, e.NodeType, strings.TrimSpace(e.Exception))
	}
	return "no reason given"
}

// dequeue takes a job off ComfyUI's queue, on its own short deadline since
// the run's has passed. It does nothing to a job that is running.
func (c *Client) dequeue(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	body, _ := json.Marshal(map[string]any{"delete": []string{id}})
	_, _ = c.do(ctx, http.MethodPost, "/queue", nil, body, nil)
}

// download fetches one output file.
func (c *Client) download(ctx context.Context, ref fileRef) (File, error) {
	if ref.Filename == "" {
		return File{}, fmt.Errorf("ComfyUI named an output file without a name")
	}
	q := url.Values{"filename": {ref.Filename}, "subfolder": {ref.Subfolder}, "type": {ref.Type}}
	req, err := c.request(ctx, http.MethodGet, "/view", q, nil)
	if err != nil {
		return File{}, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return File{}, c.unreachable(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return File{}, fmt.Errorf("ComfyUI file %s: HTTP %d", ref.Filename, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFile+1))
	if err != nil {
		return File{}, fmt.Errorf("ComfyUI file %s: %w", ref.Filename, err)
	}
	if len(data) > maxFile {
		return File{}, fmt.Errorf("ComfyUI file %s is over %d MiB", ref.Filename, maxFile>>20)
	}
	return File{Name: path.Base(ref.Filename), ContentType: contentType(ref.Filename, data), Data: data}, nil
}

// contentType is a file's media type, from its name, else its bytes.
func contentType(name string, data []byte) string {
	if t := mime.TypeByExtension(strings.ToLower(path.Ext(name))); t != "" {
		t, _, _ = strings.Cut(t, ";")
		return t
	}
	return http.DetectContentType(data)
}

// do sends a request with an optional JSON body and decodes a JSON reply
// into v (if v isn't nil), for any status.
func (c *Client) do(ctx context.Context, method, p string, q url.Values, body []byte, v any) (int, error) {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := c.request(ctx, method, p, q, r)
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, c.unreachable(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxReply+1))
	if err != nil {
		return resp.StatusCode, fmt.Errorf("ComfyUI %s: %w", p, err)
	}
	if len(data) > maxReply {
		return resp.StatusCode, fmt.Errorf("ComfyUI %s: reply over %d MiB", p, maxReply>>20)
	}
	if v != nil && len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, v); err != nil && resp.StatusCode == http.StatusOK {
			return resp.StatusCode, fmt.Errorf("ComfyUI %s: reply isn't the JSON expected: %w", p, err)
		}
	}
	return resp.StatusCode, nil
}

func (c *Client) request(ctx context.Context, method, p string, q url.Values, body io.Reader) (*http.Request, error) {
	u := *c.base
	u.Path += p
	u.RawQuery = q.Encode()
	return http.NewRequestWithContext(ctx, method, u.String(), body)
}

// unreachable explains a request that didn't reach ComfyUI, unless the run
// was canceled.
func (c *Client) unreachable(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
		return ue.Err
	}
	return fmt.Errorf("ComfyUI isn't reachable at %s: start it with systemctl --user start comfyui (the comfyui skill): %w", c.base, err)
}
