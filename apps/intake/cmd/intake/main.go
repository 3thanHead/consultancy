// Command intake runs the intake service, the consultancy web service on the
// system diagram: it takes the public site's intake form and makes a lead in
// the lead service. Booking discovery calls (#96) comes here next.
package main

import (
	"os"

	"github.com/3thanHead/consultancy/apps/intake/internal/httpapi"
	"github.com/3thanHead/consultancy/apps/intake/internal/leads"
	"github.com/3thanHead/consultancy/packages/go/config"
	"github.com/3thanHead/consultancy/packages/go/logging"
	"github.com/3thanHead/consultancy/packages/go/server"
)

func main() {
	cfg := config.Load("intake", 8085)
	log := logging.New(cfg)

	lead, err := leads.New(config.String("LEAD_URL", "http://localhost:8082"))
	if err != nil {
		log.Error("invalid lead service URL", "err", err)
		os.Exit(1)
	}

	if err := server.Run(cfg, log, httpapi.NewRouter(lead, log)); err != nil {
		log.Error("server exited", "err", err)
		os.Exit(1)
	}
}
