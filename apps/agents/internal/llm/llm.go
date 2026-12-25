// Package llm picks the language model every agent uses: a fake one by
// default, so the agents run locally and in tests with no key or network,
// an open-weight model on Ollama (local or on the home lab), or one from a
// hosted OpenAI-compatible API. Nothing switches between them by itself.
package llm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"google.golang.org/adk/model"

	"github.com/3thanHead/consultancy/packages/go/config"
)

// Ollama's defaults: its own address, and gpt-oss-20b, the model the owner
// tests agents on locally (it runs on a 12 GB GPU, partly on the CPU).
const (
	DefaultOllamaURL     = "http://localhost:11434"
	DefaultOllamaModel   = "gpt-oss:20b"
	DefaultOllamaTimeout = 3 * time.Minute
)

// DefaultOpenAIURL is OpenAI's API. AGENTS_OPENAI_URL points the adapter at
// another OpenAI-compatible API instead.
const DefaultOpenAIURL = "https://api.openai.com/v1"

// DefaultOpenAITimeout caps one call to a hosted API.
const DefaultOpenAITimeout = 2 * time.Minute

// Config chooses the model.
type Config struct {
	// Model is AGENTS_MODEL: "fake" (the default), "ollama/<model>" or
	// "openai/<model>", such as "ollama/gpt-oss-agents" or
	// "openai/gpt-6-luna". Plain "ollama" means DefaultOllamaModel. A hosted
	// model is always named, because every call can cost money.
	Model string
	// OllamaURL is Ollama's address, without /v1.
	OllamaURL string
	// OllamaAPIKey is a bearer token, for a proxy in front of Ollama (#311).
	OllamaAPIKey config.Secret
	// OllamaTimeout caps one model call.
	OllamaTimeout time.Duration
	// OpenAIURL is a hosted OpenAI-compatible API's root, usually ending in /v1.
	OpenAIURL    string
	OpenAIAPIKey config.Secret
	// OpenAITimeout caps one model call.
	OpenAITimeout time.Duration
}

// New returns the model that cfg.Model names.
func New(ctx context.Context, cfg Config) (model.LLM, error) {
	provider, name, _ := strings.Cut(cfg.Model, "/")
	switch provider {
	case "", "fake":
		if name != "" {
			break
		}
		return Fake{}, nil
	case "ollama":
		if name == "" {
			name = DefaultOllamaModel
		}
		if cfg.OllamaURL == "" {
			return nil, fmt.Errorf("AGENTS_MODEL is %s but AGENTS_OLLAMA_URL is empty", cfg.Model)
		}
		root := strings.TrimRight(cfg.OllamaURL, "/")
		return NewOpenAI(OpenAIConfig{
			Provider:   "ollama",
			BaseURL:    root + "/v1",
			OllamaRoot: root,
			Model:      name,
			APIKey:     cfg.OllamaAPIKey,
			Timeout:    cfg.OllamaTimeout,
		})
	case "openai":
		if name == "" {
			return nil, errors.New("AGENTS_MODEL is openai without a model: name one, such as openai/gpt-6-luna")
		}
		if !cfg.OpenAIAPIKey.IsSet() {
			return nil, fmt.Errorf("AGENTS_MODEL is %s but AGENTS_OPENAI_API_KEY is not set", cfg.Model)
		}
		if cfg.OpenAIURL == "" {
			return nil, fmt.Errorf("AGENTS_MODEL is %s but AGENTS_OPENAI_URL is empty", cfg.Model)
		}
		return NewOpenAI(OpenAIConfig{
			Provider: "openai",
			BaseURL:  cfg.OpenAIURL,
			Model:    name,
			APIKey:   cfg.OpenAIAPIKey,
			Timeout:  cfg.OpenAITimeout,
		})
	}
	return nil, fmt.Errorf(`AGENTS_MODEL is %q: use "fake", "ollama/<model>" or "openai/<model>"`, cfg.Model)
}
