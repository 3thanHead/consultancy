// Package httpapi exposes the workflows service over HTTP.
package httpapi

import (
	"net/http"

	"github.com/3thanHead/consultancy/pkg/server"
)

// NewRouter returns the service's HTTP routes.
func NewRouter() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/workflows", listWorkflows)
	return mux
}

// listWorkflows lists the running workflows. There are none until the state
// machine (#58) and the workflow templates (#267) exist.
func listWorkflows(w http.ResponseWriter, _ *http.Request) {
	server.WriteJSON(w, http.StatusOK, map[string]any{"workflows": []any{}})
}
