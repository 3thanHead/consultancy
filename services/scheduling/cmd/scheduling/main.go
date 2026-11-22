// Command scheduling runs the scheduling service: appointment booking and calendar integration.
package main

import (
	"os"

	"github.com/3thanHead/auto-consultant/pkg/config"
	"github.com/3thanHead/auto-consultant/pkg/logging"
	"github.com/3thanHead/auto-consultant/pkg/server"
	"github.com/3thanHead/auto-consultant/services/scheduling/internal/httpapi"
)

func main() {
	cfg := config.Load("scheduling", 8082)
	log := logging.New(cfg)

	if err := server.Run(cfg, log, httpapi.NewRouter()); err != nil {
		log.Error("server exited", "err", err)
		os.Exit(1)
	}
}
