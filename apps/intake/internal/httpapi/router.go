// Package httpapi exposes the intake service over HTTP. The public gateway
// sends it the site's intake form, at /api/v1/intake, rate-limited per visitor.
package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"

	"github.com/3thanHead/consultancy/apps/intake/internal/intake"
	"github.com/3thanHead/consultancy/packages/go/server"
)

const maxBody = 64 << 10

// Leads creates leads: the lead service, or a fake in tests.
type Leads interface {
	Create(ctx context.Context, l intake.Lead) (string, error)
}

// NewRouter returns the service's HTTP routes.
func NewRouter(leads Leads, log *slog.Logger) http.Handler {
	h := &handlers{leads: leads, log: log}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/intake", h.intake)
	return mux
}

type handlers struct {
	leads Leads
	log   *slog.Logger
}

// intake takes a project request from the public site's intake form. Anyone
// can send one, so the answer never says anything about the lead it makes, and
// a filled-in honeypot gets the same answer without making one.
func (h *handlers) intake(w http.ResponseWriter, r *http.Request) {
	var req intake.Request
	if !decode(w, r, &req) {
		writeError(w, http.StatusBadRequest,
			"body must be one JSON object with name, email, company, website, phone, workflow and nickname")
		return
	}
	received := map[string]string{"status": "received"}
	if req.Caught() {
		h.log.Info("intake honeypot filled; no lead made")
		server.WriteJSON(w, http.StatusAccepted, received)
		return
	}
	l, fields := req.Lead()
	if fields != nil {
		server.WriteJSON(w, http.StatusBadRequest, map[string]any{"error": "some fields need fixing", "fields": fields})
		return
	}
	id, err := h.leads.Create(r.Context(), l)
	if err != nil {
		h.log.Error("create intake lead", "err", err)
		writeError(w, http.StatusBadGateway, "the request couldn't be saved; try again")
		return
	}
	// Never log who the lead is.
	h.log.Info("intake lead created", "lead", id)
	server.WriteJSON(w, http.StatusAccepted, received)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return false
	}
	_, err := dec.Token()
	return err == io.EOF
}

func writeError(w http.ResponseWriter, status int, msg string) {
	server.WriteJSON(w, status, map[string]string{"error": msg})
}
