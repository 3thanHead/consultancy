package gcs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// TokenSource gives the OAuth access token sent with each request. An empty
// token sends none.
type TokenSource interface {
	Token(ctx context.Context) (string, error)
}

// NoTokens sends no token, for the emulator.
type NoTokens struct{}

// Token implements TokenSource.
func (NoTokens) Token(context.Context) (string, error) { return "", nil }

// DefaultMetadataURL is where Cloud Run's metadata server gives the service
// account's access token.
const DefaultMetadataURL = "http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token"

// MetadataTokens gets the access token of the service account a Cloud Run
// service (or any Google Cloud compute) runs as, from its metadata server,
// and keeps it until a minute before it expires. Outside Google Cloud there
// is no metadata server, and every request fails with an error saying so.
type MetadataTokens struct {
	// URL is DefaultMetadataURL when empty.
	URL string
	// HTTPClient is a client with a 10 second timeout when nil.
	HTTPClient *http.Client

	mu      sync.Mutex
	token   string
	expires time.Time
}

// Invalidate forgets the kept token, so the next Token asks the metadata
// server again. The Store calls it when GCS answers 401.
func (m *MetadataTokens) Invalidate() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.token = ""
}

// Token implements TokenSource.
func (m *MetadataTokens) Token(ctx context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.token != "" && time.Now().Before(m.expires) {
		return m.token, nil
	}
	u, client := m.URL, m.HTTPClient
	if u == "" {
		u = DefaultMetadataURL
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Metadata-Flavor", "Google")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("the metadata server isn't reachable (gcs runs only on Google Cloud; use storage.Local locally): %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the metadata server answered %d", resp.StatusCode)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(raw, &tok); err != nil {
		return "", fmt.Errorf("the metadata server's token: %w", err)
	}
	if tok.AccessToken == "" {
		return "", errors.New("the metadata server gave no token")
	}
	m.token = tok.AccessToken
	m.expires = time.Now().Add(time.Duration(tok.ExpiresIn)*time.Second - time.Minute)
	return m.token, nil
}
