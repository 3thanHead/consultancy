// Package search finds businesses on the web for agents. Searcher is the
// interface; OSM searches OpenStreetMap, Unavailable stands in when there is
// no search (AGENTS_SEARCH=none), and Static answers from memory, for local
// runs and tests.
package search

import (
	"context"
	"errors"
	"sync"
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

// ErrQuery is wrapped by the error a Searcher answers to a query it can't
// use. The error says how to ask instead, and a harness needn't count the
// search: nothing was searched.
var ErrQuery = errors.New("the search can't use this query")

// ErrUnavailable is what Unavailable answers. An agent gets it as the
// tool's error, so its wording tells the model what to do instead.
var ErrUnavailable = errors.New("web search isn't turned on: check the companies in the brief, or finish")

// Unavailable is the Searcher when there is no web search: every search
// fails with ErrUnavailable.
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
