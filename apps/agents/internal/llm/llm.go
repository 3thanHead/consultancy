// Package llm picks the language model every agent uses: a fake one by
// default, so the agents run locally and in tests with no key or network,
// an open-weight model on Ollama (local or on the home lab), one from a hosted
// OpenAI-compatible API, or Gemini. Nothing switches between them by itself.
package llm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"google.golang.org/adk/model"
	"google.golang.org/adk/model/gemini"
	"google.golang.org/genai"

	"github.com/3thanHead/consultancy/packages/go/config"
)

// DefaultGeminiModel is the free-tier Flash-Lite model (#521).
const DefaultGeminiModel = "gemini-3.1-flash-lite"

// Ollama's defaults: its own address, and gpt-oss-20b, the model the owner
// tests agents on locally (it runs on a 12 GB GPU, partly on the CPU).
const (
	DefaultOllamaURL     = "http://localhost:11434"
	DefaultOllamaModel   = "gpt-oss:20b"
	DefaultOllamaTimeout = 3 * time.Minute
)

// DefaultOpenAITimeout caps one call to a hosted API. Its URL, model and key
// have no defaults: calls can cost money, so each is set on purpose.
const DefaultOpenAITimeout = 2 * time.Minute

// Config chooses the model.
type Config struct {
	// Kind is "fake" (the default), "ollama", "openai" or "gemini".
	Kind         string
	GeminiModel  string
	GeminiAPIKey config.Secret
	// OllamaURL is Ollama's address, without /v1.
	OllamaURL   string
	OllamaModel string
	// OllamaAPIKey is a bearer token, for a proxy in front of Ollama (#311).
	OllamaAPIKey config.Secret
	// OllamaTimeout caps one model call.
	OllamaTimeout time.Duration
	// OpenAIURL is a hosted OpenAI-compatible API's root, usually ending in /v1.
	OpenAIURL    string
	OpenAIModel  string
	OpenAIAPIKey config.Secret
	// OpenAITimeout caps one model call.
	OpenAITimeout time.Duration
}

// New returns the model that cfg.Kind names.
func New(ctx context.Context, cfg Config) (model.LLM, error) {
	switch cfg.Kind {
	case "", "fake":
		return Fake{}, nil
	case "gemini":
		if !cfg.GeminiAPIKey.IsSet() {
			return nil, errors.New("AGENTS_MODEL is gemini but GEMINI_API_KEY is not set")
		}
		if cfg.GeminiModel == "" {
			return nil, errors.New("AGENTS_MODEL is gemini but GEMINI_MODEL is empty")
		}
		m, err := gemini.NewModel(ctx, cfg.GeminiModel, &genai.ClientConfig{
			APIKey:  cfg.GeminiAPIKey.Reveal(),
			Backend: genai.BackendGeminiAPI,
		})
		if err != nil {
			return nil, fmt.Errorf("gemini: %w", err)
		}
		return m, nil
	case "ollama":
		if cfg.OllamaURL == "" || cfg.OllamaModel == "" {
			return nil, errors.New("AGENTS_MODEL is ollama but AGENTS_OLLAMA_URL or AGENTS_OLLAMA_MODEL is empty")
		}
		root := strings.TrimRight(cfg.OllamaURL, "/")
		return NewOpenAI(OpenAIConfig{
			Provider:   "ollama",
			BaseURL:    root + "/v1",
			OllamaRoot: root,
			Model:      cfg.OllamaModel,
			APIKey:     cfg.OllamaAPIKey,
			Timeout:    cfg.OllamaTimeout,
		})
	case "openai":
		var missing []string
		if cfg.OpenAIURL == "" {
			missing = append(missing, "AGENTS_OPENAI_URL")
		}
		if cfg.OpenAIModel == "" {
			missing = append(missing, "AGENTS_OPENAI_MODEL")
		}
		if !cfg.OpenAIAPIKey.IsSet() {
			missing = append(missing, "AGENTS_OPENAI_API_KEY")
		}
		if len(missing) > 0 {
			return nil, fmt.Errorf("AGENTS_MODEL is openai but these are not set: %s", strings.Join(missing, ", "))
		}
		return NewOpenAI(OpenAIConfig{
			Provider: "openai",
			BaseURL:  cfg.OpenAIURL,
			Model:    cfg.OpenAIModel,
			APIKey:   cfg.OpenAIAPIKey,
			Timeout:  cfg.OpenAITimeout,
		})
	}
	return nil, fmt.Errorf(`AGENTS_MODEL is %q: use "fake", "ollama", "openai" or "gemini"`, cfg.Kind)
}
