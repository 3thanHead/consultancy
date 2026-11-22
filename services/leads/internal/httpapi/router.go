// Package httpapi exposes the leads service over HTTP.
package httpapi

import (
	"net/http"

	"github.com/3thanHead/auto-consultant/pkg/server"
)

// NewRouter returns the service's HTTP routes.
func NewRouter() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/leads", listLeads)
	return mux
}

// TODO: replace with a real implementation backed by storage.
func listLeads(w http.ResponseWriter, _ *http.Request) {
	server.WriteJSON(w, http.StatusOK, map[string]any{"leads": []any{}})
}
