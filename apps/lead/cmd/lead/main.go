// Command lead keeps the leads: possible clients from the website, the
// research agent, the web plugin and manual entry.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/3thanHead/consultancy/apps/lead/internal/httpapi"
	"github.com/3thanHead/consultancy/apps/lead/internal/lead"
	"github.com/3thanHead/consultancy/apps/lead/internal/lead/postgres"
	"github.com/3thanHead/consultancy/packages/go/config"
	"github.com/3thanHead/consultancy/packages/go/logging"
	"github.com/3thanHead/consultancy/packages/go/server"
)

func main() {
	cfg := config.Load("lead", 8082)
	log := logging.New(cfg)
	if err := run(cfg, log); err != nil {
		log.Error("lead stopped", "err", err)
		os.Exit(1)
	}
}

func run(cfg config.Config, log *slog.Logger) error {
	store, closeStore, ready, err := newStore(context.Background(), cfg, config.String("LEAD_STORE", "memory"))
	if err != nil {
		return fmt.Errorf("lead store: %w", err)
	}
	defer closeStore()
	return server.Run(cfg, log, httpapi.NewRouter(store, log), ready...)
}

// newStore returns the store that kind names: "memory" (the default) or
// "postgres", the lead database on the server in DATABASE_URL. With postgres,
// it also returns a /readyz check that pings the database.
func newStore(ctx context.Context, cfg config.Config, kind string) (lead.Store, func(), []server.Check, error) {
	switch kind {
	case "memory":
		return lead.NewMemoryStore(), func() {}, nil, nil
	case "postgres":
		s, err := postgres.Open(ctx, cfg.DatabaseURL)
		if err != nil {
			return nil, nil, nil, err
		}
		return s, s.Close, []server.Check{s.Ping}, nil
	}
	return nil, nil, nil, fmt.Errorf(`LEAD_STORE is %q: use "memory" or "postgres"`, kind)
}
