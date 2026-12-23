// Command gateway is the public API entrypoint for the web frontend. It
// routes /api/v1/* requests to the internal domain services.
package main

import (
	"os"

	"github.com/3thanHead/consultancy/apps/gateway/internal/httpapi"
	"github.com/3thanHead/consultancy/packages/go/config"
	"github.com/3thanHead/consultancy/packages/go/logging"
	"github.com/3thanHead/consultancy/packages/go/server"
)

func main() {
	cfg := config.Load("gateway", 8080)
	log := logging.New(cfg)

	upstreams := httpapi.Upstreams{
		Workflows: config.String("WORKFLOWS_URL", "http://localhost:8081"),
		Lead:      config.String("LEAD_URL", "http://localhost:8082"),
		Agents:    config.String("AGENTS_URL", "http://localhost:8083"),
		Intake:    config.String("INTAKE_URL", "http://localhost:8085"),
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

	// The intake form's limit per visitor; the default depends on where it runs.
	onCloudRun := config.String("K_SERVICE", "") != ""
	edge := httpapi.Edge{BehindProxy: onCloudRun, Intake: httpapi.DefaultIntakeRate(onCloudRun)}
	if s := config.String("INTAKE_RATE_LIMIT", ""); s != "" {
		if edge.Intake, err = httpapi.ParseRate(s); err != nil {
			log.Error("invalid INTAKE_RATE_LIMIT", "err", err)
			os.Exit(1)
		}
	}

	router, err := httpapi.NewRouter(upstreams, tokens, staff, edge)
	if err != nil {
		log.Error("invalid upstream config", "err", err)
		os.Exit(1)
	}

	if err := server.Run(cfg, log, router); err != nil {
		log.Error("server exited", "err", err)
		os.Exit(1)
	}
}
