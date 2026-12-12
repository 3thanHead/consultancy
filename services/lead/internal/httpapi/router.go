// Package httpapi exposes the lead service over HTTP.
//
// Leads hold people's contact details, and requests don't carry a verified
// identity yet (#27, #28), so the public gateway must not route to it.
package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/3thanHead/consultancy/pkg/server"
	"github.com/3thanHead/consultancy/services/lead/internal/lead"
)

const (
	maxBody      = 64 << 10
	defaultLimit = 50
	maxLimit     = 200
)

// NewRouter returns the service's HTTP routes.
func NewRouter(store lead.Store, log *slog.Logger) http.Handler {
	h := &handlers{store: store, log: log}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/leads", h.create)
	mux.HandleFunc("GET /v1/leads", h.list)
	mux.HandleFunc("GET /v1/leads/{id}", h.get)
	return mux
}

type handlers struct {
	store lead.Store
	log   *slog.Logger
}

func (h *handlers) create(w http.ResponseWriter, r *http.Request) {
	var n lead.New
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	err := dec.Decode(&n)
	if err == nil {
		if _, next := dec.Token(); next != io.EOF {
			err = errors.New("more than one JSON value")
		}
	}
	if err != nil {
		writeError(w, http.StatusBadRequest,
			"body must be one JSON object with source, company (name, domain), contact (name, email, phone) and notes")
		return
	}
	n, err = n.Clean()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	l, err := h.store.Create(r.Context(), n)
	if err != nil {
		h.log.Error("create lead", "err", err)
		writeError(w, http.StatusInternalServerError, "the lead couldn't be saved")
		return
	}
	// Never log who the lead is.
	h.log.Info("lead created", "lead", l.ID, "source", l.Source)
	w.Header().Set("Location", "/v1/leads/"+l.ID)
	server.WriteJSON(w, http.StatusCreated, l)
}

func (h *handlers) list(w http.ResponseWriter, r *http.Request) {
	limit := defaultLimit
	if q := r.URL.Query().Get("limit"); q != "" {
		n, err := strconv.Atoi(q)
		if err != nil || n < 1 || n > maxLimit {
			writeError(w, http.StatusBadRequest, "limit must be a number from 1 to "+strconv.Itoa(maxLimit))
			return
		}
		limit = n
	}
	leads, err := h.store.List(r.Context(), limit)
	if err != nil {
		h.log.Error("list leads", "err", err)
		writeError(w, http.StatusInternalServerError, "the leads couldn't be read")
		return
	}
	server.WriteJSON(w, http.StatusOK, map[string]any{"leads": leads})
}

func (h *handlers) get(w http.ResponseWriter, r *http.Request) {
	l, err := h.store.Get(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, lead.ErrNotFound):
		writeError(w, http.StatusNotFound, "no such lead")
	case err != nil:
		h.log.Error("get lead", "err", err)
		writeError(w, http.StatusInternalServerError, "the lead couldn't be read")
	default:
		server.WriteJSON(w, http.StatusOK, l)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	server.WriteJSON(w, status, map[string]string{"error": msg})
}
