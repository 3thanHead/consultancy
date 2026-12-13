package search

import (
	"context"
	"iter"
	"strings"
	"testing"

	"google.golang.org/adk/model"
	"google.golang.org/genai"
)

// groundedModel answers a search the way Gemini does: text, with the pages
// it found in the grounding metadata.
type groundedModel struct{ req *model.LLMRequest }

func (m *groundedModel) Name() string { return "grounded" }

func (m *groundedModel) GenerateContent(_ context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	m.req = req
	return func(yield func(*model.LLMResponse, error) bool) {
		yield(&model.LLMResponse{
			Content: genai.NewContentFromText("Acme Plumbing (acme.test)", genai.RoleModel),
			GroundingMetadata: &genai.GroundingMetadata{GroundingChunks: []*genai.GroundingChunk{
				{Web: &genai.GroundingChunkWeb{Title: "acme.test", URI: "https://redirect.test/1"}},
				{},
			}},
		}, nil)
	}
}

func TestGeminiUsesGoogleSearchAndKeepsItsSources(t *testing.T) {
	m := &groundedModel{}
	res, err := NewGemini(m).Search(context.Background(), "plumbers in Boise")
	if err != nil {
		t.Fatal(err)
	}
	if res.Answer != "Acme Plumbing (acme.test)" || len(res.Sources) != 1 || res.Sources[0].Title != "acme.test" {
		t.Errorf("result = %+v", res)
	}
	if len(m.req.Config.Tools) != 1 || m.req.Config.Tools[0].GoogleSearch == nil {
		t.Errorf("tools = %+v, want Google Search only", m.req.Config.Tools)
	}
	if !strings.Contains(m.req.Contents[0].Parts[0].Text, "plumbers in Boise") {
		t.Error("the query isn't in the prompt")
	}
}

func TestStaticRecordsQueries(t *testing.T) {
	s := &Static{Result: Result{Answer: "Acme"}}
	res, err := s.Search(context.Background(), "plumbers")
	if err != nil || res.Answer != "Acme" || len(s.Queries()) != 1 || s.Queries()[0] != "plumbers" {
		t.Errorf("got %+v, %v, queries %q", res, err, s.Queries())
	}
}
