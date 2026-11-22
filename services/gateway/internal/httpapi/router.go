// Package httpapi implements the gateway's routing to backend services.
package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"

	"github.com/3thanHead/auto-consultant/pkg/server"
)

// Upstreams holds base URLs of the internal services.
type Upstreams struct {
	Leads      string
	Scheduling string
	Contracts  string
}

// NewRouter builds the gateway router. Requests to /api/v1/<resource>
// are forwarded to the owning service with the /api prefix stripped.
// When tokens is non-nil, each upstream request carries a Google ID token
// for that upstream (required for private Cloud Run services).
func NewRouter(u Upstreams, tokens TokenSource) (http.Handler, error) {
	routes := map[string]string{
		"leads":        u.Leads,
		"appointments": u.Scheduling,
		"contracts":    u.Contracts,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/status", func(w http.ResponseWriter, _ *http.Request) {
		server.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	for resource, raw := range routes {
		target, err := url.Parse(raw)
		if err != nil || target.Scheme == "" || target.Host == "" {
			return nil, fmt.Errorf("upstream for %q: invalid URL %q", resource, raw)
		}
		proxy := http.StripPrefix("/api", newProxy(target, tokens))
		mux.Handle("/api/v1/"+resource, proxy)
		mux.Handle("/api/v1/"+resource+"/", proxy)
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
