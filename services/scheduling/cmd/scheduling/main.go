// Command scheduling runs the scheduling service: appointment booking and calendar integration.
package main

import (
	"os"

	"github.com/3thanHead/consultancy/pkg/config"
	"github.com/3thanHead/consultancy/pkg/logging"
	"github.com/3thanHead/consultancy/pkg/server"
	"github.com/3thanHead/consultancy/services/scheduling/internal/httpapi"
)

func main() {
	cfg := config.Load("scheduling", 8082)
	log := logging.New(cfg)

	if err := server.Run(cfg, log, httpapi.NewRouter()); err != nil {
		log.Error("server exited", "err", err)
		os.Exit(1)
	}
}
