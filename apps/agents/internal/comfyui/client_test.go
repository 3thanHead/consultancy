package comfyui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeServer plays ComfyUI's API: it takes one job, reports it finished
// after polls polls, and serves its file.
type fakeServer struct {
	mu       sync.Mutex
	polls    int
	graph    map[string]Node
	refuse   bool
	fail     bool
	never    bool
	deleted  []string
	fileType string
}

func (f *fakeServer) handler(t *testing.T) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /prompt", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Prompt   map[string]Node `json:"prompt"`
			ClientID string          `json:"client_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ClientID == "" {
			t.Errorf("queue body: %v, client_id %q", err, body.ClientID)
		}
		f.mu.Lock()
		f.graph = body.Prompt
		f.mu.Unlock()
		if f.refuse {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error": {"message": "Prompt outputs failed validation"}, "node_errors": {"101": {"class_type": "UNETLoader", "errors": [{"message": "Value not in list", "details": "unet_name: 'missing.safetensors'"}]}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"prompt_id": "job-1", "number": 1, "node_errors": {}}`))
	})
	mux.HandleFunc("GET /history/{id}", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.polls++
		done := f.polls >= 2 && !f.never
		f.mu.Unlock()
		if r.PathValue("id") != "job-1" || !done {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		if f.fail {
			_, _ = w.Write([]byte(`{"job-1": {"outputs": {}, "status": {"status_str": "error", "completed": false, "messages": [["execution_start", {}], ["execution_error", {"node_id": "3", "node_type": "KSampler", "exception_message": "CUDA out of memory"}]]}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"job-1": {"outputs": {"4": {"images": [{"filename": "img_00001_.png", "subfolder": "", "type": "temp"}]}}, "status": {"status_str": "success", "completed": true, "messages": []}}}`))
	})
	mux.HandleFunc("GET /view", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		f.mu.Lock()
		f.fileType = q.Get("type")
		f.mu.Unlock()
		if q.Get("filename") != "img_00001_.png" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("\x89PNG\r\n\x1a\nfake"))
	})
	mux.HandleFunc("POST /queue", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Delete []string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.deleted = append(f.deleted, body.Delete...)
		f.mu.Unlock()
	})
	return mux
}

func newClient(t *testing.T, f *fakeServer, timeout time.Duration) *Client {
	t.Helper()
	srv := httptest.NewServer(f.handler(t))
	t.Cleanup(srv.Close)
	c, err := NewClient(ClientConfig{URL: srv.URL, PollInterval: time.Millisecond, Timeout: timeout})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func values(t *testing.T, w *Workflow) map[string]any {
	t.Helper()
	v, err := w.Resolve(map[string]any{"prompt": "a red door", "seed": int64(7)})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestClientRun(t *testing.T) {
	f := &fakeServer{}
	w := mustLoad(t)
	files, err := newClient(t, f, time.Minute).Run(context.Background(), w, values(t, w))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Name != "img_00001_.png" || files[0].ContentType != "image/png" || !strings.HasPrefix(string(files[0].Data), "\x89PNG") {
		t.Fatalf("files = %+v", files)
	}
	if f.graph["1"].Inputs["text"] != "a red door" || f.graph["3"].Inputs["seed"] != float64(7) {
		t.Errorf("ComfyUI got graph %v, want the prompt and seed filled in", f.graph)
	}
	if f.fileType != "temp" {
		t.Errorf("view type = %q, want temp, as the history said", f.fileType)
	}
}

func TestClientSaysWhyComfyUIRefused(t *testing.T) {
	w := mustLoad(t)
	_, err := newClient(t, &fakeServer{refuse: true}, time.Minute).Run(context.Background(), w, values(t, w))
	if err == nil || !strings.Contains(err.Error(), "missing.safetensors") || !strings.Contains(err.Error(), "UNETLoader") {
		t.Errorf("err = %v, want the node and the missing model", err)
	}
}

func TestClientSaysWhyAJobFailed(t *testing.T) {
	w := mustLoad(t)
	_, err := newClient(t, &fakeServer{fail: true}, time.Minute).Run(context.Background(), w, values(t, w))
	if err == nil || !strings.Contains(err.Error(), "CUDA out of memory") || !strings.Contains(err.Error(), "KSampler") {
		t.Errorf("err = %v, want the node and its error", err)
	}
}

func TestClientTimesOutAndDequeues(t *testing.T) {
	f := &fakeServer{never: true}
	w := mustLoad(t)
	_, err := newClient(t, f, 50*time.Millisecond).Run(context.Background(), w, values(t, w))
	if err == nil || !strings.Contains(err.Error(), "didn't finish") {
		t.Errorf("err = %v, want a timeout", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.deleted) != 1 || f.deleted[0] != "job-1" {
		t.Errorf("deleted %v, want the job taken off the queue", f.deleted)
	}
}

func TestClientCanceled(t *testing.T) {
	f := &fakeServer{never: true}
	w := mustLoad(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	// The run's own deadline is shorter than the client's.
	if _, err := newClient(t, f, time.Minute).Run(ctx, w, values(t, w)); err == nil {
		t.Error("a run past its deadline worked")
	}
}

func TestClientUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	c, err := NewClient(ClientConfig{URL: url})
	if err != nil {
		t.Fatal(err)
	}
	w := mustLoad(t)
	_, err = c.Run(context.Background(), w, values(t, w))
	if err == nil || !strings.Contains(err.Error(), "isn't reachable") || !strings.Contains(err.Error(), "AGENTS_IMAGES=fake") {
		t.Errorf("err = %v, want advice on starting ComfyUI", err)
	}
}

func TestNewClientRefusesBadURL(t *testing.T) {
	for _, u := range []string{"localhost:8188", "ftp://host", "http://"} {
		if _, err := NewClient(ClientConfig{URL: u}); err == nil {
			t.Errorf("NewClient(%q) worked", u)
		}
	}
}

func TestFake(t *testing.T) {
	w := mustLoad(t)
	v, err := w.Resolve(map[string]any{"prompt": "a red door", "seed": int64(7), "width": int64(256)})
	if err != nil {
		t.Fatal(err)
	}
	files, err := Fake{}.Run(context.Background(), w, v)
	if err != nil || len(files) != 1 || files[0].ContentType != "image/png" {
		t.Fatalf("got %+v, %v", files, err)
	}
}
