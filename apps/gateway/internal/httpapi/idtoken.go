package httpapi

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// TokenSource returns an ID token for the given audience.
type TokenSource interface {
	Token(ctx context.Context, audience string) (string, error)
}

const defaultMetadataURL = "http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/identity"

// Google ID tokens are valid for 1 hour; refresh well before expiry.
const tokenTTL = 50 * time.Minute

// MetadataTokenSource fetches Google-signed ID tokens from the GCE/Cloud Run
// metadata server and caches them per audience.
type MetadataTokenSource struct {
	client      *http.Client
	metadataURL string
	now         func() time.Time

	mu    sync.Mutex
	cache map[string]cachedToken
}

type cachedToken struct {
	value   string
	expires time.Time
}

// NewMetadataTokenSource returns a token source backed by the metadata server.
func NewMetadataTokenSource() *MetadataTokenSource {
	return &MetadataTokenSource{
		client:      &http.Client{Timeout: 5 * time.Second},
		metadataURL: defaultMetadataURL,
		now:         time.Now,
		cache:       map[string]cachedToken{},
	}
}

// Token implements TokenSource.
func (s *MetadataTokenSource) Token(ctx context.Context, audience string) (string, error) {
	s.mu.Lock()
	if t, ok := s.cache[audience]; ok && s.now().Before(t.expires) {
		s.mu.Unlock()
		return t.value, nil
	}
	s.mu.Unlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		s.metadataURL+"?audience="+url.QueryEscape(audience), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Metadata-Flavor", "Google")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch id token: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
	if err != nil {
		return "", fmt.Errorf("read id token: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fetch id token: metadata server returned %d", resp.StatusCode)
	}

	token := strings.TrimSpace(string(body))
	s.mu.Lock()
	s.cache[audience] = cachedToken{value: token, expires: s.now().Add(tokenTTL)}
	s.mu.Unlock()
	return token, nil
}

// idTokenTransport adds a Google ID token to each upstream request. It uses
// X-Serverless-Authorization so Cloud Run IAM authenticates the gateway while
// any end-user Authorization header passes through to the service untouched.
type idTokenTransport struct {
	base     http.RoundTripper
	audience string
	tokens   TokenSource
}

func (t *idTokenTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	token, err := t.tokens.Token(r.Context(), t.audience)
	if err != nil {
		return nil, err
	}
	r = r.Clone(r.Context())
	r.Header.Set("X-Serverless-Authorization", "Bearer "+token)
	return t.base.RoundTrip(r)
}
