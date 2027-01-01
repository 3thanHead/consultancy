// Command agents runs the platform's AI agents, built with Google's Agent
// Development Kit (ADK) for Go. Each agent is a package in internal/agents;
// what they share is in the other packages of internal/. See the
// add-agent skill for the layout.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/3thanHead/consultancy/apps/agents/internal/agents/hello"
	"github.com/3thanHead/consultancy/apps/agents/internal/agents/images"
	"github.com/3thanHead/consultancy/apps/agents/internal/agents/leads"
	"github.com/3thanHead/consultancy/apps/agents/internal/comfyui"
	"github.com/3thanHead/consultancy/apps/agents/internal/httpapi"
	"github.com/3thanHead/consultancy/apps/agents/internal/knowledge"
	"github.com/3thanHead/consultancy/apps/agents/internal/lead"
	"github.com/3thanHead/consultancy/apps/agents/internal/llm"
	"github.com/3thanHead/consultancy/apps/agents/internal/registry"
	"github.com/3thanHead/consultancy/apps/agents/internal/search"
	"github.com/3thanHead/consultancy/apps/agents/internal/usage"
	"github.com/3thanHead/consultancy/apps/agents/internal/usage/postgres"
	"github.com/3thanHead/consultancy/apps/agents/internal/webpage"
	"github.com/3thanHead/consultancy/packages/go/config"
	"github.com/3thanHead/consultancy/packages/go/logging"
	"github.com/3thanHead/consultancy/packages/go/server"
	"github.com/3thanHead/consultancy/packages/go/storage"
	"github.com/3thanHead/consultancy/packages/go/storage/gcs"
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
	modelName := config.String("AGENTS_MODEL", "fake")
	base, err := llm.New(context.Background(), llm.Config{
		Model:         modelName,
		OllamaURL:     config.String("AGENTS_OLLAMA_URL", llm.DefaultOllamaURL),
		OllamaAPIKey:  config.SecretString("AGENTS_OLLAMA_API_KEY", ""),
		OllamaTimeout: config.Duration("AGENTS_OLLAMA_TIMEOUT", llm.DefaultOllamaTimeout),
		OpenAIURL:     config.String("AGENTS_OPENAI_URL", llm.DefaultOpenAIURL),
		OpenAIAPIKey:  config.SecretString("AGENTS_OPENAI_API_KEY", ""),
		OpenAITimeout: config.Duration("AGENTS_OPENAI_TIMEOUT", llm.DefaultOpenAITimeout),
	})
	if err != nil {
		return fmt.Errorf("model: %w", err)
	}
	perMinute := config.Int("AGENTS_MAX_REQUESTS_PER_MINUTE", 10)
	perDay := config.Int("AGENTS_MAX_REQUESTS_PER_DAY", 400)
	// Every call's tokens are counted, for the session the run is part of.
	model := llm.Limit(usage.Count(base, modelName), perMinute, perDay)
	log.Info("agents model", "setting", modelName, "model", model.Name(), "max_per_minute", perMinute, "max_per_day", perDay)

	fetcher := webpage.NewFetcher(webpage.FetcherConfig{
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
	// AGENTS_SEARCH picks web search: "langsearch" searches the whole web
	// with LangSearch, free within a daily allowance, with a key (#568);
	// "osm" searches OpenStreetMap, which is free and needs no key (#529);
	// "none" (the default) has no search, so a leads run checks the companies
	// in its brief.
	searchKind := config.String("AGENTS_SEARCH", "none")
	var searcher search.Searcher
	switch searchKind {
	case "none":
		searcher = search.Unavailable{}
	case "langsearch":
		key := config.SecretString("AGENTS_LANGSEARCH_API_KEY", "")
		if !key.IsSet() {
			return errors.New("AGENTS_SEARCH=langsearch needs AGENTS_LANGSEARCH_API_KEY (agents README, \"Web search\")")
		}
		if searcher, err = search.NewLangSearch(search.LangSearchConfig{
			URL:     config.String("AGENTS_LANGSEARCH_URL", search.DefaultLangSearchURL),
			APIKey:  key,
			Timeout: config.Duration("AGENTS_SEARCH_TIMEOUT", 45*time.Second),
		}); err != nil {
			return err
		}
	case "osm":
		searcher = search.NewOSM(search.OSMConfig{
			NominatimURL: config.String("AGENTS_OSM_NOMINATIM_URL", search.DefaultNominatimURL),
			OverpassURLs: strings.Split(config.String("AGENTS_OSM_OVERPASS_URLS", strings.Join(search.DefaultOverpassURLs, ",")), ","),
			UserAgent:    config.String("AGENTS_USER_AGENT", "ConsultancyBot/0.1"),
			Timeout:      config.Duration("AGENTS_SEARCH_TIMEOUT", 45*time.Second),
		})
	default:
		return fmt.Errorf("AGENTS_SEARCH=%q: use none, langsearch or osm", searchKind)
	}
	log.Info("agents search", "search", searchKind)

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

	files, err := newFileStore()
	if err != nil {
		return fmt.Errorf("agents storage: %w", err)
	}
	comfy, err := newComfyUI()
	if err != nil {
		return err
	}
	imagesAgent, err := images.New(images.Config{ComfyUI: comfy, Store: files})
	if err != nil {
		return fmt.Errorf("images agent: %w", err)
	}
	log.Info("agents images", "images", config.String("AGENTS_IMAGES", "fake"), "storage", config.String("AGENTS_STORAGE", "local"))

	agents, err := registry.New(log, helloAgent, leadsAgent, imagesAgent)
	if err != nil {
		return fmt.Errorf("agents: %w", err)
	}
	sessions, closeSessions, ready, err := newSessionStore(context.Background(), cfg, config.String("AGENTS_STORE", "memory"))
	if err != nil {
		return fmt.Errorf("agents store: %w", err)
	}
	defer closeSessions()
	return server.Run(cfg, log, httpapi.NewRouter(agents, sessions, files, log), ready...)
}

// newSessionStore returns where each session's token total is kept, as
// AGENTS_STORE says: "memory" (the default, lost on restart) or "postgres",
// the agents database on the server in DATABASE_URL. With postgres, it also
// returns a /readyz check that pings the database.
func newSessionStore(ctx context.Context, cfg config.Config, kind string) (usage.Store, func(), []server.Check, error) {
	switch kind {
	case "memory":
		return usage.NewMemoryStore(), func() {}, nil, nil
	case "postgres":
		s, err := postgres.Open(ctx, cfg.DatabaseURL)
		if err != nil {
			return nil, nil, nil, err
		}
		return s, s.Close, []server.Check{s.Ping}, nil
	}
	return nil, nil, nil, fmt.Errorf(`AGENTS_STORE is %q: use "memory" or "postgres"`, kind)
}

// newFileStore returns where the agents keep the files they make, such as
// the image agent's pictures, as AGENTS_STORAGE says: "local" (the default),
// a folder, AGENTS_STORAGE_DIR; or "gcs", the Cloud Storage bucket
// AGENTS_STORAGE_BUCKET, which works only on Google Cloud (#216 makes it).
func newFileStore() (storage.Store, error) {
	switch kind := config.String("AGENTS_STORAGE", "local"); kind {
	case "local":
		return storage.NewLocal(config.String("AGENTS_STORAGE_DIR", ".data/media"))
	case "gcs":
		return gcs.New(gcs.Config{Bucket: config.String("AGENTS_STORAGE_BUCKET", "")})
	default:
		return nil, fmt.Errorf(`AGENTS_STORAGE is %q: use "local" or "gcs"`, kind)
	}
}

// newComfyUI returns what runs the image workflows, as AGENTS_IMAGES says:
// "fake" (the default) makes placeholder pictures with no ComfyUI; "comfyui"
// runs them on the ComfyUI server at AGENTS_COMFYUI_URL (the comfyui skill).
func newComfyUI() (comfyui.Runner, error) {
	switch kind := config.String("AGENTS_IMAGES", "fake"); kind {
	case "fake":
		return comfyui.Fake{}, nil
	case "comfyui":
		return comfyui.NewClient(comfyui.ClientConfig{
			URL:     config.String("AGENTS_COMFYUI_URL", comfyui.DefaultURL),
			Timeout: config.Duration("AGENTS_COMFYUI_TIMEOUT", comfyui.DefaultTimeout),
		})
	default:
		return nil, fmt.Errorf(`AGENTS_IMAGES is %q: use "fake" or "comfyui"`, kind)
	}
}
