// Command workflows runs the workflows service, which moves each client
// through the business process as a state machine: stages, gates, timers and
// events.
package main

import (
	"os"

	"github.com/3thanHead/consultancy/pkg/config"
	"github.com/3thanHead/consultancy/pkg/logging"
	"github.com/3thanHead/consultancy/pkg/server"
	"github.com/3thanHead/consultancy/services/workflows/internal/httpapi"
)

func main() {
	cfg := config.Load("workflows", 8081)
	log := logging.New(cfg)

	if err := server.Run(cfg, log, httpapi.NewRouter()); err != nil {
		log.Error("server exited", "err", err)
		os.Exit(1)
	}
}
