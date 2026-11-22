// Command leads runs the leads service: lead discovery, enrichment and qualification.
package main

import (
	"os"

	"github.com/3thanHead/auto-consultant/pkg/config"
	"github.com/3thanHead/auto-consultant/pkg/logging"
	"github.com/3thanHead/auto-consultant/pkg/server"
	"github.com/3thanHead/auto-consultant/services/leads/internal/httpapi"
)

func main() {
	cfg := config.Load("leads", 8081)
	log := logging.New(cfg)

	if err := server.Run(cfg, log, httpapi.NewRouter()); err != nil {
		log.Error("server exited", "err", err)
		os.Exit(1)
	}
}
