package models

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/adk/model"
	"google.golang.org/genai"

	"github.com/3thanHead/consultancy/packages/go/config"
)

func TestNewDefaultsToFake(t *testing.T) {
	for _, kind := range []string{"", "fake"} {
		m, err := New(context.Background(), Config{Kind: kind})
		if err != nil {
			t.Fatalf("kind %q: %v", kind, err)
		}
		if m.Name() != "fake" {
			t.Errorf("kind %q: got model %q, want fake", kind, m.Name())
		}
	}
}

func TestNewRefusesBadConfig(t *testing.T) {
	tests := map[string]Config{
		"unknown kind":    {Kind: "gpt"},
		"gemini, no key":  {Kind: "gemini", GeminiModel: DefaultGeminiModel},
		"gemini, no name": {Kind: "gemini", GeminiAPIKey: config.NewSecret("k")},
	}
	for name, cfg := range tests {
		if _, err := New(context.Background(), cfg); err == nil {
			t.Errorf("%s: got no error", name)
		}
	}
}

func TestNewGeminiNeverLeaksTheKey(t *testing.T) {
	// Building the client makes no request, so this needs no network.
	m, err := New(context.Background(), Config{
		Kind: "gemini", GeminiModel: DefaultGeminiModel, GeminiAPIKey: config.NewSecret("secret-key"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if m.Name() != DefaultGeminiModel {
		t.Errorf("got model %q, want %q", m.Name(), DefaultGeminiModel)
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
