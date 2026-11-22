// Command contracts runs the contracts service: contract generation and e-signature workflows.
package main

import (
	"os"

	"github.com/3thanHead/auto-consultant/pkg/config"
	"github.com/3thanHead/auto-consultant/pkg/logging"
	"github.com/3thanHead/auto-consultant/pkg/server"
	"github.com/3thanHead/auto-consultant/services/contracts/internal/httpapi"
)

func main() {
	cfg := config.Load("contracts", 8083)
	log := logging.New(cfg)

	if err := server.Run(cfg, log, httpapi.NewRouter()); err != nil {
		log.Error("server exited", "err", err)
		os.Exit(1)
	}
}
