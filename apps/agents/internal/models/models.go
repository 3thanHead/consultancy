// Package models picks the language model every agent uses: a fake one by
// default, so the agents run locally and in tests with no key or network, or
// Gemini.
package models

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/adk/model"
	"google.golang.org/adk/model/gemini"
	"google.golang.org/genai"

	"github.com/3thanHead/consultancy/packages/go/config"
)

// DefaultGeminiModel is the free-tier Flash-Lite model (#521).
const DefaultGeminiModel = "gemini-3.1-flash-lite"

// Config chooses the model.
type Config struct {
	// Kind is "fake" (the default) or "gemini".
	Kind         string
	GeminiModel  string
	GeminiAPIKey config.Secret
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
	}
	return nil, fmt.Errorf(`AGENTS_MODEL is %q: use "fake" or "gemini"`, cfg.Kind)
}
