// Command gateway is the public API entrypoint for the web frontend. It
// routes /api/v1/* requests to the internal domain services.
package main

import (
	"os"

	"github.com/3thanHead/auto-consultant/pkg/config"
	"github.com/3thanHead/auto-consultant/pkg/logging"
	"github.com/3thanHead/auto-consultant/pkg/server"
	"github.com/3thanHead/auto-consultant/services/gateway/internal/httpapi"
)

func main() {
	cfg := config.Load("gateway", 8080)
	log := logging.New(cfg)

	upstreams := httpapi.Upstreams{
		Leads:      config.String("LEADS_URL", "http://localhost:8081"),
		Scheduling: config.String("SCHEDULING_URL", "http://localhost:8082"),
		Contracts:  config.String("CONTRACTS_URL", "http://localhost:8083"),
	}

	router, err := httpapi.NewRouter(upstreams)
	if err != nil {
		log.Error("invalid upstream config", "err", err)
		os.Exit(1)
	}

	if err := server.Run(cfg, log, router); err != nil {
		log.Error("server exited", "err", err)
		os.Exit(1)
	}
}
