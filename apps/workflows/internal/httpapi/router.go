// Package httpapi exposes the workflows service over HTTP.
package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/3thanHead/consultancy/apps/workflows/internal/workflow"
	"github.com/3thanHead/consultancy/packages/go/server"
)

// localActor starts every run until requests carry a verified identity
// (IAP in #275, the identity provider in #276).
const localActor = "unauthenticated"

// maxBody caps a start request's body.
const maxBody = 1 << 20

// NewRouter returns the service's HTTP routes.
func NewRouter(e *workflow.Engine, log *slog.Logger) http.Handler {
	h := &handlers{e: e, log: log}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/workflows", h.list)
	mux.HandleFunc("GET /v1/workflows/{name}", h.get)
	mux.HandleFunc("POST /v1/workflows/{name}/runs", h.start)
	mux.HandleFunc("GET /v1/workflows/runs/{id}", h.run)
	return mux
}

type handlers struct {
	e   *workflow.Engine
	log *slog.Logger
}

// summary is a workflow without its steps: what a caller needs to start it.
type summary struct {
	Name        string                     `json:"name"`
	Description string                     `json:"description"`
	Inputs      map[string]workflow.Input  `json:"inputs"`
	Outputs     map[string]workflow.Output `json:"outputs"`
}

func (h *handlers) list(w http.ResponseWriter, _ *http.Request) {
	out := []summary{}
	for _, d := range h.e.Definitions() {
		out = append(out, summary{d.Name, d.Description, d.Inputs, d.Outputs})
	}
	server.WriteJSON(w, http.StatusOK, map[string]any{"workflows": out})
}

func (h *handlers) get(w http.ResponseWriter, r *http.Request) {
	d, ok := h.e.Definition(r.PathValue("name"))
	if !ok {
		writeError(w, http.StatusNotFound, "no such workflow")
		return
	}
	server.WriteJSON(w, http.StatusOK, d)
}

type startRequest struct {
	Inputs map[string]string `json:"inputs"`
}

func (h *handlers) start(w http.ResponseWriter, r *http.Request) {
	var req startRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.More() {
		writeError(w, http.StatusBadRequest, `body must be {"inputs": {"NAME": "string value", ...}}`)
		return
	}
	run, err := h.e.Start(r.Context(), r.PathValue("name"), req.Inputs, localActor)
	switch {
	case errors.Is(err, workflow.ErrUnknownWorkflow):
		writeError(w, http.StatusNotFound, "no such workflow")
	case errors.Is(err, workflow.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, err.Error())
	case err != nil:
		h.log.Error("start workflow run", "workflow", r.PathValue("name"), "err", err)
		writeError(w, http.StatusInternalServerError, "the run couldn't be saved")
	default:
		server.WriteJSON(w, http.StatusCreated, run)
	}
}

func (h *handlers) run(w http.ResponseWriter, r *http.Request) {
	run, err := h.e.Get(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, workflow.ErrNotFound):
		writeError(w, http.StatusNotFound, "no such run")
	case err != nil:
		h.log.Error("get workflow run", "err", err)
		writeError(w, http.StatusInternalServerError, "the run couldn't be read")
	default:
		server.WriteJSON(w, http.StatusOK, run)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	server.WriteJSON(w, status, map[string]string{"error": msg})
}
