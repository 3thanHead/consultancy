package leads

import (
	"context"
	"iter"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"google.golang.org/adk/model"
	"google.golang.org/genai"
)

func TestTheRepoDocsLoad(t *testing.T) {
	dir, err := FindDocsDir()
	if err != nil {
		t.Fatal(err)
	}
	k, err := LoadKnowledge(dir, DefaultDocs)
	if err != nil {
		t.Fatalf("the leads agent can't load the repo's docs: %v", err)
	}
	if len(k.Docs) != len(DefaultDocs) || len(k.Services) == 0 {
		t.Errorf("docs = %d, services = %q", len(k.Docs), k.Services)
	}
	if slices.ContainsFunc(k.Services, func(s string) bool { return strings.EqualFold(s, notAService) }) {
		t.Errorf("%q counted as a service", notAService)
	}
}

func TestLoadKnowledge(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("services.md", "# Services\n\n## Who we work with\n\nSmall firms.\n\n## Portals \n\n### Signs\n\n## Apps\n")
	write("other.md", "## Not a service\n")

	k, err := LoadKnowledge(dir, []string{"services.md", " other.md", ""})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(k.Services, []string{"Portals", "Apps"}) || len(k.Docs) != 2 {
		t.Errorf("services = %q, docs = %d", k.Services, len(k.Docs))
	}
	if s, ok := k.service(" portals"); !ok || s != "Portals" {
		t.Errorf("service(portals) = %q, %v", s, ok)
	}

	for name, docs := range map[string][]string{
		"no services doc": {"other.md"},
		"missing doc":     {"services.md", "nope.md"},
		"a path":          {"../services.md"},
	} {
		if _, err := LoadKnowledge(dir, docs); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
	write("big.md", strings.Repeat("x", maxDocBytes+1))
	if _, err := LoadKnowledge(dir, []string{"services.md", "big.md"}); err == nil {
		t.Error("loaded a doc over the size limit")
	}
}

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

func TestModelSearchUsesGoogleSearchAndKeepsItsSources(t *testing.T) {
	m := &groundedModel{}
	res, err := NewModelSearch(m).Search(context.Background(), "plumbers in Boise")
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
