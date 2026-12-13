// Package lead is the agents' repository for leads: Store is what an agent
// may do with leads, Client does it through the lead service's API
// (LEAD_URL), and MemoryStore keeps them in memory for tests. Agents never
// reach the lead database: the lead service owns it.
package lead

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Store is what agents may do with leads: look one up by its company's
// domain, and add one for staff to review. Nothing else: no edits, no
// stage changes, no deletes.
type Store interface {
	// Exists reports whether a lead for a company with this domain exists.
	Exists(ctx context.Context, domain string) (bool, error)
	// Add adds an unreviewed lead and returns its ID.
	Add(ctx context.Context, l New) (string, error)
}

// New is a lead an agent adds. It goes in with source research_agent and
// stage new, so staff review it.
type New struct {
	CompanyName string
	Domain      string
	Notes       string
}

// Client is a Store that uses the lead service's HTTP API.
type Client struct {
	base   string
	client *http.Client
}

// NewClient returns a client for the lead service at base, such as
// http://localhost:8082.
func NewClient(base string) *Client {
	return &Client{base: strings.TrimRight(base, "/"), client: &http.Client{Timeout: 10 * time.Second}}
}

// Exists implements Store.
func (s *Client) Exists(ctx context.Context, domain string) (bool, error) {
	q := url.Values{"q": {domain}, "limit": {"200"}}
	var body struct {
		Leads []struct {
			Company *struct {
				Domain string `json:"domain"`
			} `json:"company"`
		} `json:"leads"`
	}
	if err := s.do(ctx, http.MethodGet, "/v1/leads?"+q.Encode(), nil, http.StatusOK, &body); err != nil {
		return false, err
	}
	for _, l := range body.Leads {
		if l.Company != nil && strings.EqualFold(l.Company.Domain, domain) {
			return true, nil
		}
	}
	return false, nil
}

// Add implements Store.
func (s *Client) Add(ctx context.Context, l New) (string, error) {
	req := map[string]any{
		"source":  "research_agent",
		"company": map[string]string{"name": l.CompanyName, "domain": l.Domain},
		"notes":   l.Notes,
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := s.do(ctx, http.MethodPost, "/v1/leads", req, http.StatusCreated, &created); err != nil {
		return "", err
	}
	return created.ID, nil
}

func (s *Client) do(ctx context.Context, method, path string, in any, want int, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("lead service: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != want {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&e)
		return fmt.Errorf("lead service answered %d: %s", res.StatusCode, e.Error)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
}

// MemoryStore is a Store that keeps leads in memory. Tests use it.
type MemoryStore struct {
	mu    sync.Mutex
	added []New
	known map[string]bool
	calls int
}

// NewMemoryStore returns a store that already has leads for these domains.
func NewMemoryStore(domains ...string) *MemoryStore {
	m := &MemoryStore{known: map[string]bool{}}
	for _, d := range domains {
		m.known[strings.ToLower(d)] = true
	}
	return m
}

// Exists implements Store.
func (m *MemoryStore) Exists(_ context.Context, domain string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	return m.known[strings.ToLower(domain)], nil
}

// Add implements Store.
func (m *MemoryStore) Add(_ context.Context, l New) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	m.added = append(m.added, l)
	m.known[strings.ToLower(l.Domain)] = true
	return fmt.Sprintf("lead-%d", len(m.added)), nil
}

// Added lists the leads added, in order.
func (m *MemoryStore) Added() []New {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]New(nil), m.added...)
}

// Calls counts every call to the store.
func (m *MemoryStore) Calls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls
}
