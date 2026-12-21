// Package httpapi exposes the agents over HTTP. It's internal: only the
// gateway reaches it, for staff (the agents web app).
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
	"github.com/3thanHead/consultancy/apps/agents/internal/registry"
	"github.com/3thanHead/consultancy/packages/go/server"
)

const (
	maxBody = 256 << 10
	// runTimeout bounds one run. A leads run makes up to about 35 model
	// requests and waits for request slots (10 a minute by default), so it
	// outlasts the server's 30s write timeout; the run's route extends it.
	runTimeout = 10 * time.Minute
)

// NewRouter returns the service's HTTP routes.
func NewRouter(agents *registry.Registry, log *slog.Logger) http.Handler {
	h := &handlers{agents: agents, log: log}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/agents", h.list)
	mux.HandleFunc("POST /v1/agents/{name}/runs", h.run)
	return mux
}

type handlers struct {
	agents *registry.Registry
	log    *slog.Logger
}

func (h *handlers) list(w http.ResponseWriter, _ *http.Request) {
	server.WriteJSON(w, http.StatusOK, map[string]any{"agents": h.agents.List()})
}

type runResponse struct {
	Agent  string `json:"agent"`
	Output any    `json:"output"`
}

func (h *handlers) run(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		writeError(w, http.StatusBadRequest, "the body must be a JSON object of at most 256 KiB")
		return
	}
	if body = bytes.TrimSpace(body); len(body) == 0 || body[0] != '{' || !json.Valid(body) {
		writeError(w, http.StatusBadRequest, "the body must be a JSON object: the agent's input")
		return
	}

	stream, ok := newStream(w, r.URL.Query().Get("stream"))
	if !ok {
		writeError(w, http.StatusBadRequest, "stream must be true, false or events")
		return
	}

	deadline := time.Now().Add(runTimeout)
	_ = http.NewResponseController(w).SetWriteDeadline(deadline.Add(5 * time.Second))
	ctx, cancel := context.WithDeadline(r.Context(), deadline)
	defer cancel()

	if stream != nil {
		ctx = agentkit.WithStream(ctx, stream.event)
	}
	out, err := h.agents.Run(ctx, name, body)
	var inputErr *agentkit.InputError
	switch {
	case errors.Is(err, registry.ErrNotFound):
		writeError(w, http.StatusNotFound, "no agent named "+name)
	case errors.As(err, &inputErr):
		writeError(w, http.StatusBadRequest, inputErr.Error())
	case err != nil:
		h.log.Error("agent run failed", "agent", name, "err", err)
		if stream != nil && stream.begun() {
			stream.fail("the agent couldn't finish the run")
			return
		}
		writeError(w, http.StatusBadGateway, "the agent couldn't finish the run")
	case stream != nil:
		stream.output(out)
	default:
		server.WriteJSON(w, http.StatusOK, runResponse{Agent: name, Output: out})
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	server.WriteJSON(w, status, map[string]string{"error": msg})
}

// newStream returns how to stream a run, from its stream parameter: nil for
// none (JSON when the run ends), text for a terminal (true), or JSON lines
// for a program (events). ok is false for any other value.
func newStream(w http.ResponseWriter, mode string) (s runStream, ok bool) {
	if mode == "events" {
		return &eventWriter{w: w}, true
	}
	if mode == "" {
		return nil, true
	}
	on, err := strconv.ParseBool(mode)
	switch {
	case err != nil:
		return nil, false
	case on:
		return &streamWriter{w: w}, true
	}
	return nil, true
}
