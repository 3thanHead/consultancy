package leads

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/adk/model"
	"google.golang.org/genai"
)

// Searcher searches the web for companies.
type Searcher interface {
	Search(ctx context.Context, query string) (SearchResult, error)
}

// SearchResult is what a search found: an answer listing companies, and the
// pages it came from.
type SearchResult struct {
	Answer  string   `json:"answer"`
	Sources []Source `json:"sources,omitempty"`
}

// Source is one page a search answer came from. Title is usually the
// site's domain.
type Source struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// ModelSearch searches with Gemini's built-in Google Search tool, through m.
// It's a separate request from the agent's own, because Gemini runs the
// search itself and the agent's other tools are ours.
type ModelSearch struct{ m model.LLM }

// NewModelSearch returns a Searcher that asks m to search.
func NewModelSearch(m model.LLM) *ModelSearch { return &ModelSearch{m: m} }

// Search implements Searcher.
func (s *ModelSearch) Search(ctx context.Context, query string) (SearchResult, error) {
	prompt, err := prompts.Render("search.md", struct{ Query string }{query})
	if err != nil {
		return SearchResult{}, err
	}
	req := &model.LLMRequest{
		Model:    s.m.Name(),
		Contents: []*genai.Content{genai.NewContentFromText(prompt, genai.RoleUser)},
		Config: &genai.GenerateContentConfig{
			Tools:       []*genai.Tool{{GoogleSearch: &genai.GoogleSearch{}}},
			Temperature: genai.Ptr[float32](0.2),
		},
	}
	var res SearchResult
	var answer strings.Builder
	for resp, err := range s.m.GenerateContent(ctx, req, false) {
		if err != nil {
			return SearchResult{}, err
		}
		if resp.ErrorCode != "" {
			return SearchResult{}, fmt.Errorf("search failed: %s %s", resp.ErrorCode, resp.ErrorMessage)
		}
		if resp.Content != nil {
			for _, p := range resp.Content.Parts {
				if p != nil && p.Text != "" && !p.Thought {
					answer.WriteString(p.Text)
				}
			}
		}
		if g := resp.GroundingMetadata; g != nil {
			for _, c := range g.GroundingChunks {
				if c != nil && c.Web != nil && c.Web.URI != "" {
					res.Sources = append(res.Sources, Source{Title: c.Web.Title, URL: c.Web.URI})
				}
			}
		}
	}
	res.Answer = strings.TrimSpace(answer.String())
	if res.Answer == "" {
		return SearchResult{}, fmt.Errorf("the search found nothing")
	}
	return res, nil
}
