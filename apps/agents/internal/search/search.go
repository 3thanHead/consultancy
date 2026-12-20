// Package search finds businesses on the web for agents. Searcher is the
// interface; Gemini searches with Gemini's built-in Google Search tool,
// Unavailable stands in for models that have no search of their own (such as
// those on Ollama), and Static answers from memory, for local runs and tests.
package search

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"google.golang.org/adk/model"
	"google.golang.org/genai"
)

// Searcher searches the web for businesses.
type Searcher interface {
	Search(ctx context.Context, query string) (Result, error)
}

// Result is what a search found: an answer listing companies, and the
// pages it came from.
type Result struct {
	Answer  string   `json:"answer"`
	Sources []Source `json:"sources,omitempty"`
}

// Source is one page a search answer came from. Title is usually the
// site's domain.
type Source struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// Gemini searches with Gemini's built-in Google Search tool, through m.
// It's a separate request from the agent's own, because Gemini runs the
// search itself and the agent's other tools are ours. Search grounding isn't
// on Gemini's free tier: a free-tier key gets 429 (#529).
type Gemini struct{ m model.LLM }

// NewGemini returns a Searcher that asks m to search.
func NewGemini(m model.LLM) *Gemini { return &Gemini{m: m} }

// Search implements Searcher.
func (s *Gemini) Search(ctx context.Context, query string) (Result, error) {
	prompt, err := prompts.Render("search.md", struct{ Query string }{query})
	if err != nil {
		return Result{}, err
	}
	req := &model.LLMRequest{
		Model:    s.m.Name(),
		Contents: []*genai.Content{genai.NewContentFromText(prompt, genai.RoleUser)},
		Config: &genai.GenerateContentConfig{
			Tools:       []*genai.Tool{{GoogleSearch: &genai.GoogleSearch{}}},
			Temperature: genai.Ptr[float32](0.2),
		},
	}
	var res Result
	var answer strings.Builder
	for resp, err := range s.m.GenerateContent(ctx, req, false) {
		if err != nil {
			return Result{}, err
		}
		if resp.ErrorCode != "" {
			return Result{}, fmt.Errorf("search failed: %s %s", resp.ErrorCode, resp.ErrorMessage)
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
		return Result{}, fmt.Errorf("the search found nothing")
	}
	return res, nil
}

// ErrUnavailable is what Unavailable answers. An agent gets it as the
// tool's error, so its wording tells the model what to do instead.
var ErrUnavailable = errors.New("web search isn't available with this model: check the companies in the brief, or finish")

// Unavailable is a Searcher for models with no web search: every search
// fails with ErrUnavailable. A search provider for them is still to come.
type Unavailable struct{}

// Search implements Searcher.
func (Unavailable) Search(context.Context, string) (Result, error) {
	return Result{}, ErrUnavailable
}

// Static is a Searcher that always gives Result. Use it in tests, and
// locally where nothing may reach the web.
type Static struct {
	Result Result

	mu      sync.Mutex
	queries []string
}

// Search implements Searcher.
func (s *Static) Search(_ context.Context, q string) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queries = append(s.queries, q)
	return s.Result, nil
}

// Queries lists what was searched for, in order.
func (s *Static) Queries() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.queries...)
}
