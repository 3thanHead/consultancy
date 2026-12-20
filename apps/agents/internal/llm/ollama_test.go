package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/adk/model"
	"google.golang.org/genai"
)

// ollamaServer answers chat calls with promptTokens of usage, and /api/ps
// with the model loaded at contextLength (no /api/ps if it's 0).
func ollamaServer(t *testing.T, promptTokens, contextLength int) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/chat/completions", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":%d,"completion_tokens":1,"total_tokens":%d}}`, promptTokens, promptTokens+1)
	})
	if contextLength > 0 {
		mux.HandleFunc("GET /api/ps", func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{"models": []any{
				map[string]any{"name": "other:1b", "model": "other:1b", "context_length": 999999},
				map[string]any{"name": "llama3.2:3b", "model": "llama3.2:3b", "context_length": contextLength},
			}})
		})
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestOllamaFailsAPromptThatFilledTheContext(t *testing.T) {
	tests := []struct {
		name                  string
		promptTokens, context int
		wantErr               bool
	}{
		{"filled the context", 4095, 4096, true},
		{"fits a longer context", 10000, 32768, false},
		{"short prompt", 900, 4096, false},
		{"Ollama can't say", 4095, 0, false},
	}
	for _, tt := range tests {
		srv := ollamaServer(t, tt.promptTokens, tt.context)
		m, err := New(context.Background(), Config{Kind: "ollama", OllamaURL: srv.URL, OllamaModel: "llama3.2:3b", OllamaTimeout: DefaultOllamaTimeout})
		if err != nil {
			t.Fatal(err)
		}
		_, err = generate(t, m, &model.LLMRequest{Contents: []*genai.Content{genai.NewContentFromText("hi", genai.RoleUser)}})
		if tt.wantErr != (err != nil) {
			t.Errorf("%s: err = %v", tt.name, err)
		}
		if err != nil && !strings.Contains(err.Error(), "OLLAMA_CONTEXT_LENGTH") {
			t.Errorf("%s: the error doesn't say how to fix it: %v", tt.name, err)
		}
	}
}
