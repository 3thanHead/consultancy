package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// minOllamaContext is the smallest context Ollama gives a model. A prompt
// shorter than this can't have been cut off, so it needs no check.
const minOllamaContext = 2048

// checkOllamaContext fails a call whose prompt filled the model's context.
// Ollama keeps a prompt that's too long to its context length (4096 tokens
// unless OLLAMA_CONTEXT_LENGTH or the model says otherwise) by dropping part of it, with
// no error: an agent would lose its instruction and answer nonsense. The
// OpenAI-compatible API can't ask for a longer context, so the fix is on
// the Ollama side. If Ollama can't say what the context is (an older
// version, or a proxy that serves only /v1), the call goes through.
func (m *OpenAI) checkOllamaContext(ctx context.Context, promptTokens int32) error {
	if promptTokens < minOllamaContext-1 {
		return nil
	}
	limit := m.ollamaContextLength(ctx)
	if limit <= 0 || int(promptTokens) < limit-1 {
		return nil
	}
	return fmt.Errorf("the prompt filled the model's context of %d tokens, so Ollama cut part of it off: "+
		"give it a longer context, with a model variant or OLLAMA_CONTEXT_LENGTH (see \"Set up Ollama for the agents\" in the agents README)", limit)
}

// ollamaContextLength asks Ollama for the context length the model is
// loaded with, or returns 0 if it can't tell.
func (m *OpenAI) ollamaContextLength(ctx context.Context) int {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.cfg.OllamaRoot+"/api/ps", nil)
	if err != nil {
		return 0
	}
	if m.cfg.APIKey.IsSet() {
		req.Header.Set("Authorization", "Bearer "+m.cfg.APIKey.Reveal())
	}
	resp, err := m.client.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0
	}
	var ps struct {
		Models []struct {
			Name          string `json:"name"`
			Model         string `json:"model"`
			ContextLength int    `json:"context_length"`
		} `json:"models"`
	}
	if json.NewDecoder(resp.Body).Decode(&ps) != nil {
		return 0
	}
	want := m.cfg.Model
	if !strings.Contains(want, ":") {
		want += ":latest"
	}
	for _, loaded := range ps.Models {
		if loaded.Name == want || loaded.Model == want {
			return loaded.ContextLength
		}
	}
	return 0
}
