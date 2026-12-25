package llm

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/adk/model"
	"google.golang.org/genai"

	"github.com/3thanHead/consultancy/packages/go/config"
)

func TestNewDefaultsToFake(t *testing.T) {
	for _, name := range []string{"", "fake"} {
		m, err := New(context.Background(), Config{Model: name})
		if err != nil {
			t.Fatalf("model %q: %v", name, err)
		}
		if m.Name() != "fake" {
			t.Errorf("model %q: got model %q, want fake", name, m.Name())
		}
	}
}

func TestNewReadsProviderAndModelFromOneSetting(t *testing.T) {
	key := config.NewSecret("secret-key")
	for setting, want := range map[string]string{
		"ollama":                        DefaultOllamaModel,
		"ollama/gpt-oss-agents":         "gpt-oss-agents",
		"ollama/hf.co/org/model:Q4_K_M": "hf.co/org/model:Q4_K_M",
		"openai/gpt-6-luna":             "gpt-6-luna",
	} {
		// Building a model makes no request, so this needs no network.
		m, err := New(context.Background(), Config{Model: setting, OllamaURL: DefaultOllamaURL, OpenAIURL: DefaultOpenAIURL, OpenAIAPIKey: key})
		if err != nil {
			t.Fatalf("%s: %v", setting, err)
		}
		if m.Name() != want {
			t.Errorf("%s: got model %q, want %q", setting, m.Name(), want)
		}
	}
}

func TestNewRefusesBadConfig(t *testing.T) {
	tests := map[string]struct {
		cfg  Config
		want string
	}{
		"unknown provider":     {Config{Model: "gemini/gemini-3.5-flash-lite"}, `use "fake", "ollama/<model>" or "openai/<model>"`},
		"fake with a model":    {Config{Model: "fake/x"}, "use"},
		"hosted with no model": {Config{Model: "openai", OpenAIURL: DefaultOpenAIURL, OpenAIAPIKey: config.NewSecret("k")}, "name one"},
		"hosted with no key":   {Config{Model: "openai/gpt-6-luna", OpenAIURL: DefaultOpenAIURL}, "AGENTS_OPENAI_API_KEY"},
		"hosted with no url":   {Config{Model: "openai/gpt-6-luna", OpenAIAPIKey: config.NewSecret("k")}, "AGENTS_OPENAI_URL"},
		"ollama with no url":   {Config{Model: "ollama/gpt-oss:20b"}, "AGENTS_OLLAMA_URL"},
	}
	for name, tt := range tests {
		_, err := New(context.Background(), tt.cfg)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: err = %v, want it to say %q", name, err, tt.want)
		}
	}
}

func TestFakeRepeatsTheLastUserMessage(t *testing.T) {
	req := &model.LLMRequest{Contents: []*genai.Content{
		genai.NewContentFromText("first", genai.RoleUser),
		genai.NewContentFromText("an answer", genai.RoleModel),
		genai.NewContentFromText("second", genai.RoleUser),
	}}
	var got string
	for resp, err := range (Fake{}).GenerateContent(context.Background(), req, false) {
		if err != nil {
			t.Fatal(err)
		}
		got = resp.Content.Parts[0].Text
	}
	if !strings.Contains(got, `"second"`) {
		t.Errorf("got %q, want it to repeat %q", got, "second")
	}
}

func TestFakeSaysItDoesntUseTools(t *testing.T) {
	req := &model.LLMRequest{Config: &genai.GenerateContentConfig{Tools: []*genai.Tool{{GoogleSearch: &genai.GoogleSearch{}}}}}
	for resp, err := range (Fake{}).GenerateContent(context.Background(), req, false) {
		if err != nil {
			t.Fatal(err)
		}
		if got := resp.Content.Parts[0].Text; got != FakeNoTools {
			t.Errorf("got %q, want FakeNoTools", got)
		}
	}
}

func TestFakeReportsItsTokens(t *testing.T) {
	req := &model.LLMRequest{
		Config:   &genai.GenerateContentConfig{SystemInstruction: genai.NewContentFromText(strings.Repeat("x", 400), genai.RoleUser)},
		Contents: []*genai.Content{genai.NewContentFromText(strings.Repeat("y", 40), genai.RoleUser)},
	}
	for resp, err := range (Fake{}).GenerateContent(context.Background(), req, false) {
		if err != nil {
			t.Fatal(err)
		}
		u := resp.UsageMetadata
		if u == nil || u.PromptTokenCount != 110 || u.CandidatesTokenCount < 1 || u.TotalTokenCount != u.PromptTokenCount+u.CandidatesTokenCount {
			t.Errorf("usage = %+v, want 110 prompt tokens (440 characters), some output, and their total", u)
		}
	}
}
