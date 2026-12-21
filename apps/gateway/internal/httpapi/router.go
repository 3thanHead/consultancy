// Package httpapi implements the gateway's routing to backend services.
package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"

	"github.com/3thanHead/consultancy/packages/go/server"
)

// agentRunTimeout is how long an agent run may stream through the gateway:
// a little more than the agents service gives a run (10 minutes).
const agentRunTimeout = 11 * time.Minute

// Upstreams holds base URLs of the internal services.
type Upstreams struct {
	Workflows string
	Lead      string
	Agents    string
}

// NewRouter builds the gateway router. Requests to /api/v1/<resource>
// are forwarded to the owning service with the /api prefix stripped.
// When tokens is non-nil, each upstream request carries a Google ID token
// for that upstream (required for private Cloud Run services).
// Only those staff identifies reach the staff resources, and the service is
// told who they are in StaffHeader.
func NewRouter(u Upstreams, tokens TokenSource, staff StaffAuth) (http.Handler, error) {
	routes := []struct {
		resource, upstream string
		staff              bool
		// long is how long a response may take to write, if longer than
		// the server's 30s: an agent run streams for minutes.
		long time.Duration
	}{
		{"workflows", u.Workflows, false, 0},
		{"leads", u.Lead, true, 0},
		{"agents", u.Agents, true, agentRunTimeout},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/status", func(w http.ResponseWriter, _ *http.Request) {
		server.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.Handle("GET /api/v1/me", staffOnly(staff, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		server.WriteJSON(w, http.StatusOK, map[string]string{"email": staffEmail(r.Context())})
	})))

	for _, route := range routes {
		target, err := url.Parse(route.upstream)
		if err != nil || target.Scheme == "" || target.Host == "" {
			return nil, fmt.Errorf("upstream for %q: invalid URL %q", route.resource, route.upstream)
		}
		proxy := http.StripPrefix("/api", newProxy(target, tokens))
		if route.long > 0 {
			proxy = writeFor(route.long, proxy)
		}
		if route.staff {
			proxy = staffOnly(staff, proxy)
		}
		mux.Handle("/api/v1/"+route.resource, proxy)
		mux.Handle("/api/v1/"+route.resource+"/", proxy)
	}
	return mux, nil
}

func newProxy(target *url.URL, tokens TokenSource) *httputil.ReverseProxy {
	p := &httputil.ReverseProxy{
		// SetURL also rewrites the outbound Host header to the upstream's host,
		// which Cloud Run needs to route the request to the right service.
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.SetXForwarded()
			pr.Out.Header.Del(StaffHeader)
			if email := staffEmail(pr.In.Context()); email != "" {
				pr.Out.Header.Set(StaffHeader, email)
			}
		},
	}
	if tokens != nil {
		p.Transport = &idTokenTransport{
			base:     http.DefaultTransport,
			audience: target.Scheme + "://" + target.Host,
			tokens:   tokens,
		}
	}
	return p
}

// writeFor lets next take up to d to write its response, past the server's
// write timeout.
func writeFor(d time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(d))
		next.ServeHTTP(w, r)
	})
}
