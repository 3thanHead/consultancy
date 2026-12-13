// Command agents runs the platform's AI agents, built with Google's Agent
// Development Kit (ADK) for Go. Each agent is a package in internal/agents,
// listed and run over HTTP.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/3thanHead/consultancy/apps/agents/internal/agents"
	"github.com/3thanHead/consultancy/apps/agents/internal/agents/hello"
	"github.com/3thanHead/consultancy/apps/agents/internal/agents/leads"
	"github.com/3thanHead/consultancy/apps/agents/internal/httpapi"
	"github.com/3thanHead/consultancy/apps/agents/internal/models"
	"github.com/3thanHead/consultancy/packages/go/config"
	"github.com/3thanHead/consultancy/packages/go/logging"
	"github.com/3thanHead/consultancy/packages/go/server"
)

func main() {
	cfg := config.Load("agents", 8083)
	log := logging.New(cfg)
	if err := run(cfg, log); err != nil {
		log.Error("agents stopped", "err", err)
		os.Exit(1)
	}
}

func run(cfg config.Config, log *slog.Logger) error {
	base, err := models.New(context.Background(), models.Config{
		Kind:         config.String("AGENTS_MODEL", "fake"),
		GeminiModel:  config.String("GEMINI_MODEL", models.DefaultGeminiModel),
		GeminiAPIKey: config.SecretString("GEMINI_API_KEY", ""),
	})
	if err != nil {
		return fmt.Errorf("model: %w", err)
	}
	perMinute := config.Int("AGENTS_MAX_REQUESTS_PER_MINUTE", 10)
	perDay := config.Int("AGENTS_MAX_REQUESTS_PER_DAY", 400)
	model := models.Limit(base, perMinute, perDay)
	log.Info("agents model", "model", model.Name(), "max_per_minute", perMinute, "max_per_day", perDay)

	helloAgent, err := hello.New(model)
	if err != nil {
		return fmt.Errorf("hello agent: %w", err)
	}
	fetcher := leads.NewFetcher(leads.FetcherConfig{
		UserAgent: config.String("LEADS_USER_AGENT", "ConsultancyLeadsBot/0.1"),
		Timeout:   config.Duration("LEADS_FETCH_TIMEOUT", 10*time.Second),
	})
	docsDir := config.String("AGENTS_DOCS_DIR", "")
	if docsDir == "" {
		if docsDir, err = leads.FindDocsDir(); err != nil {
			return err
		}
	}
	knowledge, err := leads.LoadKnowledge(docsDir, strings.Split(config.String("LEADS_DOCS", strings.Join(leads.DefaultDocs, ",")), ","))
	if err != nil {
		return err
	}
	log.Info("leads agent docs", "dir", docsDir, "services", knowledge.Services)
	leadsAgent, err := leads.New(leads.Config{
		Model:     model,
		Search:    leads.NewModelSearch(model),
		Fetch:     fetcher,
		Leads:     leads.NewLeadService(config.String("LEAD_URL", "http://localhost:8082")),
		Knowledge: knowledge,
	})
	if err != nil {
		return fmt.Errorf("leads agent: %w", err)
	}

	registry, err := agents.NewRegistry(helloAgent, leadsAgent)
	if err != nil {
		return fmt.Errorf("agents: %w", err)
	}
	return server.Run(cfg, log, httpapi.NewRouter(registry, log))
}
