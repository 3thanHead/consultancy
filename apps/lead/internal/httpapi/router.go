// Package httpapi exposes the lead service over HTTP.
//
// Leads hold people's contact details, so the public gateway only lets staff
// through, and names them in staffHeader.
package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/3thanHead/consultancy/apps/lead/internal/lead"
	"github.com/3thanHead/consultancy/packages/go/server"
)

const (
	maxBody      = 64 << 10
	defaultLimit = 50
	maxLimit     = 200

	// staffHeader is the staff member making the request, set by the gateway,
	// which drops any a client sends.
	staffHeader = "X-Staff-Email"
	// nobody is recorded for changes that don't come through the gateway, such
	// as a workflow's, until those calls carry an identity too (#27).
	nobody = "unauthenticated"
)

// NewRouter returns the service's HTTP routes.
func NewRouter(store lead.Store, log *slog.Logger) http.Handler {
	h := &handlers{store: store, log: log}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/leads", h.create)
	mux.HandleFunc("GET /v1/leads", h.list)
	mux.HandleFunc("GET /v1/leads/owners", h.owners)
	mux.HandleFunc("GET /v1/leads/{id}", h.get)
	mux.HandleFunc("POST /v1/leads/{id}/stage", h.move)
	mux.HandleFunc("POST /v1/leads/{id}/owner", h.assign)
	mux.HandleFunc("GET /v1/leads/{id}/history", h.history)
	return mux
}

type handlers struct {
	store lead.Store
	log   *slog.Logger
}

func (h *handlers) create(w http.ResponseWriter, r *http.Request) {
	var n lead.New
	if !decode(w, r, &n) {
		writeError(w, http.StatusBadRequest,
			"body must be one JSON object with source, company (name, domain), contact (name, email, phone) and notes")
		return
	}
	n, err := n.Clean()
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
	server.WriteJSON(w, http.StatusCreated, view(l))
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
	q := r.URL.Query()
	f := lead.Filter{
		Source: lead.Source(q.Get("source")), Stage: lead.Stage(q.Get("stage")), Search: q.Get("q"), Limit: limit,
	}
	if owner := q.Get("owner"); owner == "none" {
		f.Unassigned = true
	} else {
		f.Owner = owner
	}
	f, err := f.Clean()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	leads, err := h.store.List(r.Context(), f)
	if err != nil {
		h.log.Error("list leads", "err", err)
		writeError(w, http.StatusInternalServerError, "the leads couldn't be read")
		return
	}
	out := make([]leadView, len(leads))
	for i, l := range leads {
		out[i] = view(l)
	}
	server.WriteJSON(w, http.StatusOK, map[string]any{"leads": out})
}

func (h *handlers) owners(w http.ResponseWriter, r *http.Request) {
	owners, err := h.store.Owners(r.Context())
	if err != nil {
		h.log.Error("list owners", "err", err)
		writeError(w, http.StatusInternalServerError, "the owners couldn't be read")
		return
	}
	server.WriteJSON(w, http.StatusOK, map[string]any{"owners": owners})
}

// leadView is a lead with the stages it can move to, so callers don't need
// the rules.
type leadView struct {
	lead.Lead
	NextStages []lead.Stage `json:"next_stages"`
}

func view(l lead.Lead) leadView { return leadView{l, lead.NextStages(l.Stage)} }

func (h *handlers) get(w http.ResponseWriter, r *http.Request) {
	l, err := h.store.Get(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, lead.ErrNotFound):
		writeError(w, http.StatusNotFound, "no such lead")
	case err != nil:
		h.log.Error("get lead", "err", err)
		writeError(w, http.StatusInternalServerError, "the lead couldn't be read")
	default:
		server.WriteJSON(w, http.StatusOK, view(l))
	}
}

func (h *handlers) move(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Stage  lead.Stage `json:"stage"`
		Reason string     `json:"reason"`
	}
	if !decode(w, r, &req) {
		writeError(w, http.StatusBadRequest, "body must be one JSON object with stage and reason")
		return
	}
	m, err := lead.Move{To: req.Stage, Reason: req.Reason, Actor: actor(r)}.Clean()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	l, err := h.store.Move(r.Context(), r.PathValue("id"), m)
	switch {
	case errors.Is(err, lead.ErrNotFound):
		writeError(w, http.StatusNotFound, "no such lead")
	case errors.Is(err, lead.ErrStage):
		writeError(w, http.StatusConflict, err.Error())
	case err != nil:
		h.log.Error("move lead", "err", err)
		writeError(w, http.StatusInternalServerError, "the lead couldn't be saved")
	default:
		h.log.Info("lead stage set", "lead", l.ID, "stage", l.Stage)
		server.WriteJSON(w, http.StatusOK, view(l))
	}
}

func (h *handlers) assign(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Owner *string `json:"owner"`
	}
	if !decode(w, r, &req) || req.Owner == nil {
		writeError(w, http.StatusBadRequest, "body must be one JSON object with owner: an email, or empty for nobody")
		return
	}
	a, err := lead.Assignment{Owner: *req.Owner, Actor: actor(r)}.Clean()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	l, err := h.store.Assign(r.Context(), r.PathValue("id"), a)
	switch {
	case errors.Is(err, lead.ErrNotFound):
		writeError(w, http.StatusNotFound, "no such lead")
	case err != nil:
		h.log.Error("assign lead", "err", err)
		writeError(w, http.StatusInternalServerError, "the lead couldn't be saved")
	default:
		h.log.Info("lead assigned", "lead", l.ID)
		server.WriteJSON(w, http.StatusOK, view(l))
	}
}

func actor(r *http.Request) string {
	if email := r.Header.Get(staffHeader); email != "" {
		return email
	}
	return nobody
}

func (h *handlers) history(w http.ResponseWriter, r *http.Request) {
	changes, err := h.store.History(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, lead.ErrNotFound):
		writeError(w, http.StatusNotFound, "no such lead")
	case err != nil:
		h.log.Error("get lead history", "err", err)
		writeError(w, http.StatusInternalServerError, "the lead couldn't be read")
	default:
		server.WriteJSON(w, http.StatusOK, map[string]any{"changes": changes})
	}
}

// decode reads the body into v. It reports whether the body was exactly one
// JSON value with only fields v has.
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
