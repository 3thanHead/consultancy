// Command agents runs the platform's AI agents, built with Google's Agent
// Development Kit (ADK) for Go. Each agent is a package in internal/agents;
// what they share is in the other packages of internal/. See the
// add-agent skill for the layout.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/3thanHead/consultancy/apps/agents/internal/agents/hello"
	"github.com/3thanHead/consultancy/apps/agents/internal/agents/leads"
	"github.com/3thanHead/consultancy/apps/agents/internal/httpapi"
	"github.com/3thanHead/consultancy/apps/agents/internal/knowledge"
	"github.com/3thanHead/consultancy/apps/agents/internal/lead"
	"github.com/3thanHead/consultancy/apps/agents/internal/llm"
	"github.com/3thanHead/consultancy/apps/agents/internal/registry"
	"github.com/3thanHead/consultancy/apps/agents/internal/search"
	"github.com/3thanHead/consultancy/apps/agents/internal/web"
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

// run wires the service: first what every agent shares (the model, the
// web, search, the consultancy's docs and the lead service), then each
// agent from those, then the registry that runs them.
func run(cfg config.Config, log *slog.Logger) error {
	kind := config.String("AGENTS_MODEL", "fake")
	base, err := llm.New(context.Background(), llm.Config{
		Kind:          kind,
		GeminiModel:   config.String("GEMINI_MODEL", llm.DefaultGeminiModel),
		GeminiAPIKey:  config.SecretString("GEMINI_API_KEY", ""),
		OllamaURL:     config.String("AGENTS_OLLAMA_URL", llm.DefaultOllamaURL),
		OllamaModel:   config.String("AGENTS_OLLAMA_MODEL", llm.DefaultOllamaModel),
		OllamaAPIKey:  config.SecretString("AGENTS_OLLAMA_API_KEY", ""),
		OllamaTimeout: config.Duration("AGENTS_OLLAMA_TIMEOUT", llm.DefaultOllamaTimeout),
	})
	if err != nil {
		return fmt.Errorf("model: %w", err)
	}
	perMinute := config.Int("AGENTS_MAX_REQUESTS_PER_MINUTE", 10)
	perDay := config.Int("AGENTS_MAX_REQUESTS_PER_DAY", 400)
	model := llm.Limit(base, perMinute, perDay)
	log.Info("agents model", "model", model.Name(), "max_per_minute", perMinute, "max_per_day", perDay)

	fetcher := web.NewFetcher(web.FetcherConfig{
		UserAgent: config.String("AGENTS_USER_AGENT", "ConsultancyBot/0.1"),
		Timeout:   config.Duration("AGENTS_FETCH_TIMEOUT", 10*time.Second),
	})
	docsDir := config.String("AGENTS_DOCS_DIR", "")
	if docsDir == "" {
		if docsDir, err = knowledge.FindDocsDir(); err != nil {
			return err
		}
	}
	docs, err := knowledge.Load(docsDir, strings.Split(config.String("AGENTS_DOCS", strings.Join(knowledge.DefaultDocs, ",")), ","))
	if err != nil {
		return err
	}
	log.Info("agents docs", "dir", docsDir, "services", docs.Services)
	leadStore := lead.NewClient(config.String("LEAD_URL", "http://localhost:8082"))
	// Only Gemini can search the web (with its own Google Search tool);
	// with any other model, a leads run checks the companies in its brief.
	var searcher search.Searcher = search.Unavailable{}
	if kind == "gemini" {
		searcher = search.NewGemini(model)
	}

	helloAgent, err := hello.New(model)
	if err != nil {
		return fmt.Errorf("hello agent: %w", err)
	}
	leadsAgent, err := leads.New(leads.Config{
		Model:     model,
		Search:    searcher,
		Fetch:     fetcher,
		Leads:     leadStore,
		Knowledge: docs,
	})
	if err != nil {
		return fmt.Errorf("leads agent: %w", err)
	}

	agents, err := registry.New(log, helloAgent, leadsAgent)
	if err != nil {
		return fmt.Errorf("agents: %w", err)
	}
	return server.Run(cfg, log, httpapi.NewRouter(agents, log))
}
