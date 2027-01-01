package comfyuitest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
)

// node is one node of a graph, as ComfyUI's API takes it.
type node struct {
	ClassType string         `json:"class_type"`
	Inputs    map[string]any `json:"inputs"`
}

// job is a graph the server was sent.
type job struct {
	output        string
	width, height any
}

// Server plays the part of ComfyUI's HTTP API the agents use, so the
// Playwright runs in CI test the whole flow (form, agent, client, storage,
// picture) with no GPU. It finishes each job at once: its output is the
// graph's PreviewImage or SaveImage node, and its file is a PNG at the size
// of the graph's first width and height inputs.
func Server() http.Handler {
	var (
		mu   sync.Mutex
		jobs = map[string]job{}
		next atomic.Int64
	)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /system_stats", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"system": map[string]any{"comfyui_version": "fake"}})
	})
	mux.HandleFunc("POST /prompt", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Prompt map[string]node `json:"prompt"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Prompt) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"message": "no graph"}, "node_errors": map[string]any{}})
			return
		}
		j := job{}
		for id, n := range body.Prompt {
			if n.ClassType == "PreviewImage" || n.ClassType == "SaveImage" {
				j.output = id
			}
			if v, ok := n.Inputs["width"]; ok && j.width == nil {
				j.width, j.height = v, n.Inputs["height"]
			}
		}
		if j.output == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"message": "Prompt has no outputs"}, "node_errors": map[string]any{}})
			return
		}
		id := fmt.Sprintf("fake-%d", next.Add(1))
		mu.Lock()
		jobs[id] = j
		mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"prompt_id": id, "number": 1, "node_errors": map[string]any{}})
	})
	mux.HandleFunc("GET /history/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		mu.Lock()
		j, ok := jobs[id]
		mu.Unlock()
		if !ok {
			writeJSON(w, http.StatusOK, map[string]any{})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{id: map[string]any{
			"outputs": map[string]any{j.output: map[string]any{
				"images": []any{map[string]any{"filename": id + ".png", "subfolder": "", "type": "temp"}},
			}},
			"status": map[string]any{"status_str": "success", "completed": true, "messages": []any{}},
		}})
	})
	mux.HandleFunc("GET /view", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSuffix(r.URL.Query().Get("filename"), ".png")
		mu.Lock()
		j, ok := jobs[id]
		mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		data, err := Picture(side(j.width), side(j.height), id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(data)
	})
	mux.HandleFunc("POST /queue", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{})
	})
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
