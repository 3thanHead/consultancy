package leads

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// LeadStore is where good fits go: the lead service.
type LeadStore interface {
	// Exists reports whether a lead for a company with this domain exists.
	Exists(ctx context.Context, domain string) (bool, error)
	// Add adds an unreviewed lead and returns its ID.
	Add(ctx context.Context, l NewLead) (string, error)
}

// NewLead is a lead the agent adds.
type NewLead struct {
	CompanyName string
	Domain      string
	Notes       string
}

// LeadService is the lead service's HTTP API.
type LeadService struct {
	base   string
	client *http.Client
}

// NewLeadService returns a client for the lead service at base, such as
// http://localhost:8082.
func NewLeadService(base string) *LeadService {
	return &LeadService{base: strings.TrimRight(base, "/"), client: &http.Client{Timeout: 10 * time.Second}}
}

// Exists implements LeadStore.
func (s *LeadService) Exists(ctx context.Context, domain string) (bool, error) {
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

// Add implements LeadStore.
func (s *LeadService) Add(ctx context.Context, l NewLead) (string, error) {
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

func (s *LeadService) do(ctx context.Context, method, path string, in any, want int, out any) error {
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
