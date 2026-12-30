// Package gcs is a storage.Store in a Google Cloud Storage bucket, for the
// cloud. It talks to GCS's JSON API with the standard library only (no SDK,
// so no gRPC or protobuf in the services that use it; decided 2026-12-30,
// #214), and gets its access tokens from the metadata server of the Cloud Run
// service it runs on. Locally, use storage.Local; the tests use a fake GCS
// server, or the fake-gcs-server emulator when TEST_GCS_EMULATOR_URL is set.
package gcs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/3thanHead/consultancy/packages/go/storage"
)

// ErrBucketNotFound means the bucket doesn't exist, or the service account
// can't see it. Put and List return it for a 404; Get, Stat and Delete can't
// tell it apart from a missing object, and return storage.ErrNotFound.
var ErrBucketNotFound = errors.New("gcs: bucket not found")

// DefaultEndpoint is Google Cloud Storage's API.
const DefaultEndpoint = "https://storage.googleapis.com"

// Config configures a Store.
type Config struct {
	// Bucket is the bucket's name.
	Bucket string
	// Endpoint is the API's base URL: DefaultEndpoint when empty, or an
	// emulator such as http://localhost:4443.
	Endpoint string
	// Tokens gives the access token sent with each request: MetadataTokens
	// (Cloud Run's service account) when nil. An emulator takes NoTokens.
	Tokens TokenSource
	// HTTPClient sends the requests: a client with a 5 minute timeout when nil.
	HTTPClient *http.Client
	// Attempts is how many times a request that failed for a reason that
	// may pass (a network error, 408, 429 or 5xx) is tried: 3 when zero.
	Attempts int
	// TempDir is where Put copies an object before sending it, so it can
	// send it again on a retry: the system's temporary folder when empty.
	TempDir string
}

// Store is a storage.Store in a GCS bucket.
type Store struct {
	bucket   string
	endpoint string
	tokens   TokenSource
	client   *http.Client
	attempts int
	tempDir  string
	backoff  time.Duration
}

var _ storage.Store = (*Store)(nil)

// bucketName is GCS's rule for bucket names without dots.
var bucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,61}[a-z0-9]$`)

// New returns a Store for cfg.Bucket. It doesn't call GCS.
func New(cfg Config) (*Store, error) {
	if !bucketName.MatchString(cfg.Bucket) {
		return nil, fmt.Errorf("gcs: bucket %q must be 3 to 63 lower case letters, digits, '-' or '_'", cfg.Bucket)
	}
	s := &Store{
		bucket:   cfg.Bucket,
		endpoint: strings.TrimSuffix(cfg.Endpoint, "/"),
		tokens:   cfg.Tokens,
		client:   cfg.HTTPClient,
		attempts: cfg.Attempts,
		tempDir:  cfg.TempDir,
		backoff:  250 * time.Millisecond,
	}
	if s.endpoint == "" {
		s.endpoint = DefaultEndpoint
	}
	if _, err := url.Parse(s.endpoint); err != nil {
		return nil, fmt.Errorf("gcs: endpoint %q: %w", cfg.Endpoint, err)
	}
	if s.tokens == nil {
		s.tokens = &MetadataTokens{}
	}
	if s.client == nil {
		s.client = &http.Client{Timeout: 5 * time.Minute}
	}
	if s.attempts <= 0 {
		s.attempts = 3
	}
	return s, nil
}

// object is GCS's JSON for an object, the fields used here.
type object struct {
	Name        string            `json:"name"`
	Size        string            `json:"size"`
	ContentType string            `json:"contentType"`
	Updated     time.Time         `json:"updated"`
	Generation  string            `json:"generation"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

func (o object) toObject() (storage.Object, error) {
	size, err := strconv.ParseInt(o.Size, 10, 64)
	if err != nil {
		return storage.Object{}, fmt.Errorf("gcs: object %q has size %q", o.Name, o.Size)
	}
	ct := o.ContentType
	if ct == "" {
		ct = storage.DefaultContentType
	}
	md := o.Metadata
	if len(md) == 0 {
		md = nil
	}
	return storage.Object{Key: o.Name, Size: size, ContentType: ct, Metadata: md, Updated: o.Updated.UTC()}, nil
}

// objectURL is the JSON API URL of key's object. url.PathEscape escapes the
// key's slashes too, as GCS needs.
func (s *Store) objectURL(key string) string {
	return s.endpoint + "/storage/v1/b/" + url.PathEscape(s.bucket) + "/o/" + url.PathEscape(key)
}

// Put implements storage.Store. It copies r to a temporary file first, so a
// retry can send it again, then uploads it in one multipart request.
func (s *Store) Put(ctx context.Context, key string, r io.Reader, opts storage.PutOptions) (storage.Object, error) {
	contentType, err := storage.CheckPut(key, opts)
	if err != nil {
		return storage.Object{}, err
	}
	if err := ctx.Err(); err != nil {
		return storage.Object{}, err
	}
	tmp, err := os.CreateTemp(s.tempDir, "gcs-put-*")
	if err != nil {
		return storage.Object{}, fmt.Errorf("gcs: put %q: %w", key, err)
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	size, err := io.Copy(tmp, readerWithContext{ctx, r})
	if err != nil {
		return storage.Object{}, fmt.Errorf("gcs: put %q: %w", key, err)
	}

	fields := map[string]any{"name": key, "contentType": contentType}
	if len(opts.Metadata) > 0 {
		fields["metadata"] = opts.Metadata
	}
	meta, err := json.Marshal(fields)
	if err != nil {
		return storage.Object{}, fmt.Errorf("gcs: put %q: %w", key, err)
	}
	// The multipart body: the object's JSON, then its bytes. Its two ends are
	// built once; the file between them is read again on each attempt.
	var head, tail bytes.Buffer
	mw := multipart.NewWriter(&head)
	jsonPart, err := mw.CreatePart(textproto.MIMEHeader{"Content-Type": {"application/json; charset=UTF-8"}})
	if err == nil {
		_, err = jsonPart.Write(meta)
	}
	if err == nil {
		_, err = mw.CreatePart(textproto.MIMEHeader{"Content-Type": {contentType}})
	}
	if err != nil {
		return storage.Object{}, fmt.Errorf("gcs: put %q: %w", key, err)
	}
	fmt.Fprintf(&tail, "\r\n--%s--\r\n", mw.Boundary())
	length := int64(head.Len()) + size + int64(tail.Len())

	u := s.endpoint + "/upload/storage/v1/b/" + url.PathEscape(s.bucket) + "/o?uploadType=multipart"
	var o object
	err = s.do(ctx, func() (*http.Request, error) {
		body := io.MultiReader(bytes.NewReader(head.Bytes()), io.NewSectionReader(tmp, 0, size), bytes.NewReader(tail.Bytes()))
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, body)
		if err != nil {
			return nil, err
		}
		req.ContentLength = length
		req.Header.Set("Content-Type", "multipart/related; boundary="+mw.Boundary())
		return req, nil
	}, &o)
	if errors.Is(err, storage.ErrNotFound) {
		return storage.Object{}, fmt.Errorf("%w: %q (put %q)", ErrBucketNotFound, s.bucket, key)
	}
	if err != nil {
		return storage.Object{}, fmt.Errorf("gcs: put %q: %w", key, err)
	}
	return o.toObject()
}

// Get implements storage.Store. It reads the object's description, then the
// bytes of that same generation, so the two always match.
func (s *Store) Get(ctx context.Context, key string) (io.ReadCloser, storage.Object, error) {
	if err := storage.ValidKey(key); err != nil {
		return nil, storage.Object{}, err
	}
	// A Put between the two requests replaces the generation: start again.
	for range 3 {
		o, err := s.stat(ctx, key)
		if err != nil {
			return nil, storage.Object{}, err
		}
		obj, err := o.toObject()
		if err != nil {
			return nil, storage.Object{}, err
		}
		u := s.objectURL(key) + "?alt=media&generation=" + url.QueryEscape(o.Generation)
		resp, err := s.send(ctx, func() (*http.Request, error) {
			return http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		})
		if errors.Is(err, storage.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, storage.Object{}, fmt.Errorf("gcs: get %q: %w", key, err)
		}
		return resp.Body, obj, nil
	}
	return nil, storage.Object{}, fmt.Errorf("gcs: get %q: replaced while being read, three times", key)
}

// Stat implements storage.Store.
func (s *Store) Stat(ctx context.Context, key string) (storage.Object, error) {
	if err := storage.ValidKey(key); err != nil {
		return storage.Object{}, err
	}
	o, err := s.stat(ctx, key)
	if err != nil {
		return storage.Object{}, err
	}
	return o.toObject()
}

func (s *Store) stat(ctx context.Context, key string) (object, error) {
	var o object
	err := s.do(ctx, func() (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, s.objectURL(key), nil)
	}, &o)
	if err != nil {
		return object{}, fmt.Errorf("gcs: stat %q: %w", key, err)
	}
	return o, nil
}

// Delete implements storage.Store.
func (s *Store) Delete(ctx context.Context, key string) error {
	if err := storage.ValidKey(key); err != nil {
		return err
	}
	err := s.do(ctx, func() (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodDelete, s.objectURL(key), nil)
	}, nil)
	if err != nil {
		return fmt.Errorf("gcs: delete %q: %w", key, err)
	}
	return nil
}

// List implements storage.Store. GCS lists in key order, a page at a time.
func (s *Store) List(ctx context.Context, prefix string) ([]storage.Object, error) {
	if err := storage.ValidPrefix(prefix); err != nil {
		return nil, err
	}
	var objs []storage.Object
	page := ""
	for {
		q := url.Values{"prefix": {prefix}}
		if page != "" {
			q.Set("pageToken", page)
		}
		u := s.endpoint + "/storage/v1/b/" + url.PathEscape(s.bucket) + "/o?" + q.Encode()
		var resp struct {
			Items         []object `json:"items"`
			NextPageToken string   `json:"nextPageToken"`
		}
		err := s.do(ctx, func() (*http.Request, error) {
			return http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		}, &resp)
		if errors.Is(err, storage.ErrNotFound) {
			return nil, fmt.Errorf("%w: %q (list %q)", ErrBucketNotFound, s.bucket, prefix)
		}
		if err != nil {
			return nil, fmt.Errorf("gcs: list %q: %w", prefix, err)
		}
		for _, o := range resp.Items {
			obj, err := o.toObject()
			if err != nil {
				return nil, err
			}
			objs = append(objs, obj)
		}
		if resp.NextPageToken == "" {
			return objs, nil
		}
		page = resp.NextPageToken
	}
}

// do sends a request (see send) and decodes its JSON reply into out, if out
// isn't nil.
func (s *Store) do(ctx context.Context, newReq func() (*http.Request, error), out any) error {
	resp, err := s.send(ctx, newReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("reading the reply: %w", err)
	}
	return nil
}

// send sends the request newReq builds, with a token, and tries again after
// a pause when it fails for a reason that may pass. It returns the reply of
// a 2xx; the caller closes its body. A 404 is storage.ErrNotFound.
func (s *Store) send(ctx context.Context, newReq func() (*http.Request, error)) (*http.Response, error) {
	var lastErr error
	for attempt := range s.attempts {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(s.backoff << (attempt - 1)):
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		req, err := newReq()
		if err != nil {
			return nil, err
		}
		token, err := s.tokens.Token(ctx)
		if err != nil {
			return nil, fmt.Errorf("access token: %w", err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := s.client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			lastErr = err
			continue
		}
		if resp.StatusCode/100 == 2 {
			return resp, nil
		}
		apiErr := readError(resp)
		if resp.StatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("%w (%v)", storage.ErrNotFound, apiErr)
		}
		if resp.StatusCode == http.StatusUnauthorized {
			// The kept token may have been revoked: get a new one and try again.
			if inv, ok := s.tokens.(interface{ Invalidate() }); ok {
				inv.Invalidate()
				lastErr = apiErr
				continue
			}
		}
		if !retryable(resp.StatusCode) {
			return nil, apiErr
		}
		lastErr = apiErr
	}
	return nil, fmt.Errorf("after %d attempts: %w", s.attempts, lastErr)
}

func retryable(status int) bool {
	return status == http.StatusRequestTimeout || status == http.StatusTooManyRequests || status >= 500
}

// APIError is an error reply from GCS.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("GCS answered %d: %s", e.Status, e.Message) }

// readError reads an error reply and closes it.
func readError(resp *http.Response) error {
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var body struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	msg := strings.TrimSpace(string(raw))
	if json.Unmarshal(raw, &body) == nil && body.Error.Message != "" {
		msg = body.Error.Message
	}
	if msg == "" {
		msg = http.StatusText(resp.StatusCode)
	}
	return &APIError{Status: resp.StatusCode, Message: msg}
}

// readerWithContext stops a copy when ctx ends.
type readerWithContext struct {
	ctx context.Context
	r   io.Reader
}

func (r readerWithContext) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}
