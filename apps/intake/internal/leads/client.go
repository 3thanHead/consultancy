// Package leads creates leads in the lead service, through its API at
// LEAD_URL. Locally that's the service `make dev` runs.
package leads

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/3thanHead/consultancy/apps/intake/internal/intake"
)

const requestTimeout = 10 * time.Second

// Client calls the lead service.
type Client struct {
	base string
	http *http.Client
}

// New returns a client for the lead service at baseURL.
func New(baseURL string) (*Client, error) {
	u, err := url.Parse(baseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("LEAD_URL must be a URL such as http://localhost:8082")
	}
	return &Client{base: strings.TrimRight(baseURL, "/"), http: &http.Client{Timeout: requestTimeout}}, nil
}

// Create adds the lead and returns its ID. Its errors never repeat the lead or
// what the service answered, since they get logged.
func (c *Client) Create(ctx context.Context, l intake.Lead) (string, error) {
	body, err := json.Marshal(l)
	if err != nil {
		return "", errors.New("encode the lead")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/leads", bytes.NewReader(body))
	if err != nil {
		return "", errors.New("build the request to the lead service")
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("call the lead service: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
		return "", fmt.Errorf("the lead service answered %d", res.StatusCode)
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&created); err != nil || created.ID == "" {
		return "", errors.New("the lead service's answer had no lead ID")
	}
	return created.ID, nil
}
