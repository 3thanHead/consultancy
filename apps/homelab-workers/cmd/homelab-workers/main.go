// Command homelab-workers runs on a home lab worker, in front of Ollama:
// it serves the worker's models to the tunnel (#303), and only to callers
// with the worker's token. Ollama has no authentication, so it listens only
// on this machine, and so does this proxy. See the README for setting up a
// worker.
package main

import (
	"log/slog"
	"net/http"
	"os"

	"github.com/3thanHead/consultancy/apps/homelab-workers/internal/httpapi"
	"github.com/3thanHead/consultancy/apps/homelab-workers/internal/worker"
	"github.com/3thanHead/consultancy/packages/go/config"
	"github.com/3thanHead/consultancy/packages/go/logging"
	"github.com/3thanHead/consultancy/packages/go/server"
)

func main() {
	cfg := config.Load("homelab-workers", 8084)
	// Unlike the Cloud Run services, a worker listens only on this machine.
	cfg.ListenHost = config.String("LISTEN_HOST", worker.DefaultListenHost)
	log := logging.New(cfg)
	if err := run(cfg, log); err != nil {
		log.Error("homelab-workers stopped", "err", err)
		os.Exit(1)
	}
}

func run(cfg config.Config, log *slog.Logger) error {
	if err := worker.CheckListenHost(cfg.ListenHost); err != nil {
		return err
	}
	s, err := worker.Load()
	if err != nil {
		return err
	}
	if !s.Token.IsSet() {
		log.Warn("HOMELAB_WORKERS_TOKEN isn't set: every model call is refused until it is")
	}
	log.Info("serving Ollama", "ollama", s.OllamaURL.String(), "timeout", s.Timeout)
	return server.Run(cfg, log, httpapi.NewRouter(s, log), worker.OllamaCheck(http.DefaultClient, s.OllamaURL))
}
