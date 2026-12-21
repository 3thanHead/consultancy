package search

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/3thanHead/consultancy/apps/agents/internal/webpage"
	"github.com/3thanHead/consultancy/packages/go/config"
)

// LangSearch searches the whole web with LangSearch's Web Search API (#568).
// Any wording works ("dentist office with older patients in Columbus, OH"),
// and an answer takes about 3 seconds. It's free: a daily token allowance,
// no card, and a 429 when the day's allowance is used up, never a bill.
//
// Most of what a web search finds for a kind of business in a place is
// directories and lists, so LangSearch sorts its results (sortHits): the
// model gets companies' own sites, including the websites the listings
// name, with a few words from each.
type LangSearch struct {
	cfg    LangSearchConfig
	client *http.Client
}

// LangSearchConfig configures LangSearch. Zero values take the defaults.
type LangSearchConfig struct {
	URL      string        // default DefaultLangSearchURL
	APIKey   config.Secret // required
	Timeout  time.Duration // per search; default 45s
	Results  int           // results asked for; default 10. Each costs tokens from the allowance
	MaxSites int           // companies given to the model; default 20
}

// DefaultLangSearchURL is LangSearch's web search endpoint.
const DefaultLangSearchURL = "https://api.langsearch.com/v1/web-search"

// excerptLen is how much of a result's text the model gets, in characters:
// enough to see what the business does, little enough that 10 results stay
// small.
const excerptLen = 240

// NewLangSearch returns a Searcher that searches with LangSearch.
func NewLangSearch(cfg LangSearchConfig) (*LangSearch, error) {
	if !cfg.APIKey.IsSet() {
		return nil, errors.New("LangSearch needs an API key")
	}
	if cfg.URL == "" {
		cfg.URL = DefaultLangSearchURL
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 45 * time.Second
	}
	if cfg.Results <= 0 {
		cfg.Results = 10
	}
	if cfg.MaxSites <= 0 {
		cfg.MaxSites = 20
	}
	return &LangSearch{cfg: cfg, client: &http.Client{Timeout: cfg.Timeout}}, nil
}

// The errors LangSearch answers with. An agent gets them as the tool's
// error, so they tell the model what to do instead.
var (
	errLangSearchUsedUp = errors.New("the web search allowance for today is used up (it resets at midnight UTC): read the companies you already found, or finish")
	errLangSearchDown   = errors.New("web search isn't working right now: read the companies you already found, or finish")
)

type langSearchReply struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		WebPages struct {
			Value []struct {
				Name    string `json:"name"`
				URL     string `json:"url"`
				Snippet string `json:"snippet"`
				Summary string `json:"summary"`
			} `json:"value"`
		} `json:"webPages"`
	} `json:"data"`
}

// Search implements Searcher.
func (s *LangSearch) Search(ctx context.Context, query string) (Result, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return Result{}, fmt.Errorf("%w: give a kind of business and a place, like \"accountants in Bristol\"", ErrQuery)
	}
	body, err := json.Marshal(map[string]any{"query": query, "count": s.cfg.Results, "summary": false})
	if err != nil {
		return Result{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.URL, bytes.NewReader(body))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Authorization", "Bearer "+s.cfg.APIKey.Reveal())
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		return Result{}, fmt.Errorf("%w (%v)", errLangSearchDown, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return Result{}, fmt.Errorf("%w (%v)", errLangSearchDown, err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return Result{}, errLangSearchUsedUp
	}
	if resp.StatusCode != http.StatusOK {
		return Result{}, fmt.Errorf("%w (LangSearch answered %d)", errLangSearchDown, resp.StatusCode)
	}
	var reply langSearchReply
	if err := json.Unmarshal(raw, &reply); err != nil {
		return Result{}, fmt.Errorf("%w (LangSearch's answer isn't JSON: %v)", errLangSearchDown, err)
	}
	if reply.Code == http.StatusTooManyRequests {
		return Result{}, errLangSearchUsedUp
	}
	if reply.Code != 0 && reply.Code != http.StatusOK {
		return Result{}, fmt.Errorf("%w (LangSearch answered code %d: %s)", errLangSearchDown, reply.Code, reply.Msg)
	}
	var hits []hit
	for _, v := range reply.Data.WebPages.Value {
		text := v.Snippet
		if text == "" {
			text = v.Summary
		}
		hits = append(hits, hit{title: v.Name, url: v.URL, text: text})
	}
	sites, listings := sortHits(hits, s.cfg.MaxSites)
	return webResult(query, sites, listings), nil
}

// webResult is what a web search gives the model: each company's own site,
// with its name and a few words, or where it was listed.
func webResult(query string, sites []site, listings int) Result {
	var b strings.Builder
	if len(sites) == 0 {
		fmt.Fprintf(&b, "The search for %q found no company's own website", query)
		if listings > 0 {
			fmt.Fprintf(&b, ", only %d directories and lists", listings)
		}
		b.WriteString(". Try other words, a nearby town or city, or another kind of business.")
		return Result{Answer: b.String()}
	}
	fmt.Fprintf(&b, "Companies' own websites found for %q", query)
	if listings > 0 {
		fmt.Fprintf(&b, " (%d directories and lists left out)", listings)
	}
	b.WriteString(":\n")
	res := Result{}
	for _, s := range sites {
		switch {
		case s.listedOn != "":
			fmt.Fprintf(&b, "- %s (listed on %s)\n", s.domain, s.listedOn)
		case s.name != "":
			fmt.Fprintf(&b, "- %s, %s: %s\n", oneLine(s.name, 80), s.domain, excerpt(s.text))
		default:
			fmt.Fprintf(&b, "- %s: %s\n", s.domain, excerpt(s.text))
		}
		res.Sources = append(res.Sources, Source{Title: s.domain, URL: s.url})
	}
	b.WriteString("Read a company's site before you judge it: these are the search's words, not the company's.")
	res.Answer = b.String()
	return res
}

// excerpt is the start of a result's text, on one line, with contact
// details removed: search results are untrusted text from the web.
func excerpt(text string) string {
	return oneLine(webpage.Redact(text), excerptLen)
}

// oneLine collapses s's whitespace and cuts it to at most n characters,
// at a word.
func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)[:n]
	cut := string(r)
	if i := strings.LastIndex(cut, " "); i > n/2 {
		cut = cut[:i]
	}
	return cut + "…"
}
