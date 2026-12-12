// Command gateway is the public API entrypoint for the web frontend. It
// routes /api/v1/* requests to the internal domain services.
package main

import (
	"os"

	"github.com/3thanHead/consultancy/pkg/config"
	"github.com/3thanHead/consultancy/pkg/logging"
	"github.com/3thanHead/consultancy/pkg/server"
	"github.com/3thanHead/consultancy/services/gateway/internal/httpapi"
)

func main() {
	cfg := config.Load("gateway", 8080)
	log := logging.New(cfg)

	upstreams := httpapi.Upstreams{
		Workflows: config.String("WORKFLOWS_URL", "http://localhost:8081"),
		Lead:      config.String("LEAD_URL", "http://localhost:8082"),
	}

	// On Cloud Run the backends are private; UPSTREAM_AUTH=google makes the
	// gateway attach an ID token for each upstream. Locally, no auth is used.
	var tokens httpapi.TokenSource
	if config.String("UPSTREAM_AUTH", "none") == "google" {
		tokens = httpapi.NewMetadataTokenSource()
	}

	// Cloud Run always sets K_SERVICE.
	staff, err := httpapi.NewStaffAuth(config.String("STAFF_AUTH", "local"),
		config.String("STAFF_EMAIL", "staff@example.com"), config.String("K_SERVICE", "") != "")
	if err != nil {
		log.Error("invalid staff sign-in config", "err", err)
		os.Exit(1)
	}

	router, err := httpapi.NewRouter(upstreams, tokens, staff)
	if err != nil {
		log.Error("invalid upstream config", "err", err)
		os.Exit(1)
	}

	if err := server.Run(cfg, log, router); err != nil {
		log.Error("server exited", "err", err)
		os.Exit(1)
	}
}
