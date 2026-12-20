// Package llm picks the language model every agent uses: a fake one by
// default, so the agents run locally and in tests with no key or network,
// an open-weight model on Ollama (local or on the home lab), or Gemini.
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

// Ollama's defaults: its own address, and a small model that can call
// tools. #537 picks the models the agents use.
const (
	DefaultOllamaURL     = "http://localhost:11434"
	DefaultOllamaModel   = "llama3.2:3b"
	DefaultOllamaTimeout = 3 * time.Minute
)

// Config chooses the model.
type Config struct {
	// Kind is "fake" (the default), "ollama" or "gemini".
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
	}
	return nil, fmt.Errorf(`AGENTS_MODEL is %q: use "fake", "ollama" or "gemini"`, cfg.Kind)
}
