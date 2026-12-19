// Package httpapi is a worker's local API: Ollama's API behind a bearer
// token, limited to the calls that run and list models.
//
// Ollama has no authentication of its own, so it listens only on this
// machine, and every caller, through the tunnel, comes here instead.
// Requests and answers pass through unchanged, streamed as Ollama sends
// them, except for the Authorization header, which stays here.
package httpapi

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"path"
	"strings"
	"time"

	"github.com/3thanHead/consultancy/apps/homelab-workers/internal/worker"
	"github.com/3thanHead/consultancy/packages/go/server"
)

// maxBody caps a request body. Chat requests with images are the largest.
const maxBody = 32 << 20

// allowed are the Ollama paths a caller may use: running and listing
// models, through the OpenAI-compatible API (/v1, which the agents service
// uses) and Ollama's own (/api). Managing models (pull, push, create, copy,
// delete, blobs) isn't proxied, so a caller can't fill the disk or remove
// a model; the worker's owner does that on the machine.
var allowed = map[string]bool{
	"/v1/chat/completions": true,
	"/v1/completions":      true,
	"/v1/embeddings":       true,
	"/v1/models":           true,
	"/api/chat":            true,
	"/api/generate":        true,
	"/api/embed":           true,
	"/api/embeddings":      true,
	"/api/tags":            true,
	"/api/show":            true,
	"/api/ps":              true,
	"/api/version":         true,
}

// modelPrefix is OpenAI's "retrieve a model": /v1/models/{name}. A name may
// hold slashes (hf.co/org/model).
const modelPrefix = "/v1/models/"

// NewRouter returns the worker's handler. /healthz and /readyz are added by
// server.Run and need no token.
func NewRouter(s worker.Settings, log *slog.Logger) http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(s.OllamaURL)
			r.Out.Header.Del("Authorization")
		},
		// Flush every write, so a streamed answer reaches the caller token
		// by token (Ollama streams NDJSON, which isn't flushed by default).
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			var tooLarge *http.MaxBytesError
			switch {
			case errors.As(err, &tooLarge):
				writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("the request body is over %d MiB", maxBody>>20))
			case errors.Is(err, context.DeadlineExceeded):
				log.Warn("ollama call timed out", "path", r.URL.Path, "timeout", s.Timeout)
				writeError(w, http.StatusGatewayTimeout, fmt.Sprintf("Ollama took longer than %s", s.Timeout))
			case errors.Is(err, context.Canceled):
				// The caller went away; there's no one to answer.
			default:
				log.Warn("ollama unavailable", "path", r.URL.Path, "err", err)
				writeError(w, http.StatusBadGateway, "Ollama is unavailable on this worker")
			}
		},
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.Token.IsSet() {
			writeError(w, http.StatusServiceUnavailable, "the worker has no token set (HOMELAB_WORKERS_TOKEN)")
			return
		}
		if !authorized(r, s.Token.Reveal()) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="homelab-workers"`)
			writeError(w, http.StatusUnauthorized, "missing or wrong bearer token")
			return
		}
		if !allowedPath(r) {
			writeError(w, http.StatusNotFound, "not a model call this worker serves")
			return
		}

		// A model's answer can take minutes, past the server's write
		// timeout, and a large body over a slow tunnel can take longer than
		// its read timeout, so each call gets its own deadlines instead.
		ctx, cancel := context.WithTimeout(r.Context(), s.Timeout)
		defer cancel()
		rc := http.NewResponseController(w)
		if err := rc.SetReadDeadline(time.Now().Add(s.Timeout)); err != nil {
			log.Warn("can't extend the read deadline; large requests may be cut off", "err", err)
		}
		if err := rc.SetWriteDeadline(time.Now().Add(s.Timeout + 5*time.Second)); err != nil {
			log.Warn("can't extend the write deadline; long answers may be cut off", "err", err)
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		proxy.ServeHTTP(w, r.WithContext(ctx))
	})
}

// authorized reports whether r carries "Authorization: Bearer <token>",
// compared in constant time.
func authorized(r *http.Request, token string) bool {
	scheme, got, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(token)) == 1
}

// allowedPath reports whether r is for a path in allowed. A path that isn't
// already clean ("/api/chat/../pull") or has escaped characters is refused
// rather than interpreted.
func allowedPath(r *http.Request) bool {
	p := r.URL.Path
	if r.URL.RawPath != "" || path.Clean(p) != p {
		return false
	}
	if allowed[p] {
		return true
	}
	return r.Method == http.MethodGet && strings.HasPrefix(p, modelPrefix) && len(p) > len(modelPrefix)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	server.WriteJSON(w, status, map[string]string{"error": msg})
}
