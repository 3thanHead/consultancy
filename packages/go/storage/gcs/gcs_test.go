package gcs_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/3thanHead/consultancy/packages/go/storage"
	"github.com/3thanHead/consultancy/packages/go/storage/gcs"
	"github.com/3thanHead/consultancy/packages/go/storage/storagetest"
)

const testToken = "test-token"

type staticTokens string

func (s staticTokens) Token(context.Context) (string, error) { return string(s), nil }

type failingTokens struct{}

func (failingTokens) Token(context.Context) (string, error) { return "", errors.New("no token") }

// fakeGCS is the part of GCS's JSON API that gcs uses, in memory. It lists
// two objects a page, so paging is exercised.
type fakeGCS struct {
	bucket string
	mu     sync.Mutex
	objs   map[string]fakeObject
	gen    int64
	// fail answers the next requests with these statuses, one each.
	fail     []int
	requests atomic.Int64
}

type fakeObject struct {
	data        []byte
	contentType string
	metadata    map[string]string
	generation  int64
	updated     time.Time
}

func newFake(t *testing.T) (*fakeGCS, *gcs.Store) {
	t.Helper()
	f := &fakeGCS{bucket: "test-bucket", objs: map[string]fakeObject{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	s, err := gcs.New(gcs.Config{Bucket: f.bucket, Endpoint: srv.URL, Tokens: staticTokens(testToken), TempDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	return f, s
}

func (f *fakeGCS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.requests.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.fail) > 0 {
		status := f.fail[0]
		f.fail = f.fail[1:]
		apiError(w, status, "injected failure")
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+testToken {
		apiError(w, http.StatusUnauthorized, "no token")
		return
	}
	path := r.URL.EscapedPath()
	upload := "/upload/storage/v1/b/" + f.bucket + "/o"
	objects := "/storage/v1/b/" + f.bucket + "/o"
	switch {
	case path == upload && r.Method == http.MethodPost && r.URL.Query().Get("uploadType") == "multipart":
		f.upload(w, r)
	case path == objects && r.Method == http.MethodGet:
		f.list(w, r)
	case strings.HasPrefix(path, objects+"/"):
		name, err := url.PathUnescape(strings.TrimPrefix(path, objects+"/"))
		if err != nil || strings.Contains(strings.TrimPrefix(path, objects+"/"), "/") {
			apiError(w, http.StatusBadRequest, "object name not escaped")
			return
		}
		f.object(w, r, name)
	default:
		apiError(w, http.StatusNotFound, "no such route "+r.Method+" "+path)
	}
}

func apiError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": status, "message": msg}})
}

func (f *fakeGCS) resource(name string, o fakeObject) map[string]any {
	m := map[string]any{
		"kind": "storage#object", "bucket": f.bucket, "name": name,
		"size": strconv.Itoa(len(o.data)), "contentType": o.contentType,
		"generation": strconv.FormatInt(o.generation, 10), "updated": o.updated.Format(time.RFC3339Nano),
	}
	if len(o.metadata) > 0 {
		m["metadata"] = o.metadata
	}
	return m
}

func (f *fakeGCS) upload(w http.ResponseWriter, r *http.Request) {
	mt, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/related" {
		apiError(w, http.StatusBadRequest, "want multipart/related")
		return
	}
	if r.ContentLength <= 0 {
		apiError(w, http.StatusLengthRequired, "want a Content-Length")
		return
	}
	mr := multipart.NewReader(r.Body, params["boundary"])
	part, err := mr.NextPart()
	if err != nil {
		apiError(w, http.StatusBadRequest, "no metadata part")
		return
	}
	var meta struct {
		Name        string            `json:"name"`
		ContentType string            `json:"contentType"`
		Metadata    map[string]string `json:"metadata"`
	}
	if err := json.NewDecoder(part).Decode(&meta); err != nil || meta.Name == "" {
		apiError(w, http.StatusBadRequest, "bad metadata part")
		return
	}
	part, err = mr.NextPart()
	if err != nil {
		apiError(w, http.StatusBadRequest, "no media part")
		return
	}
	if part.Header.Get("Content-Type") != meta.ContentType {
		apiError(w, http.StatusBadRequest, "media part's content type differs")
		return
	}
	data, err := io.ReadAll(part)
	if err != nil {
		apiError(w, http.StatusBadRequest, "media part: "+err.Error())
		return
	}
	if _, err := mr.NextPart(); err != io.EOF {
		apiError(w, http.StatusBadRequest, "more than two parts")
		return
	}
	f.gen++
	o := fakeObject{data: data, contentType: meta.ContentType, metadata: meta.Metadata, generation: f.gen, updated: time.Now().UTC()}
	f.objs[meta.Name] = o
	_ = json.NewEncoder(w).Encode(f.resource(meta.Name, o))
}

func (f *fakeGCS) object(w http.ResponseWriter, r *http.Request, name string) {
	o, ok := f.objs[name]
	if !ok {
		apiError(w, http.StatusNotFound, "No such object: "+f.bucket+"/"+name)
		return
	}
	switch r.Method {
	case http.MethodGet:
		if r.URL.Query().Get("alt") == "media" {
			if g := r.URL.Query().Get("generation"); g != "" && g != strconv.FormatInt(o.generation, 10) {
				apiError(w, http.StatusNotFound, "No such object generation")
				return
			}
			w.Header().Set("Content-Type", o.contentType)
			_, _ = w.Write(o.data)
			return
		}
		_ = json.NewEncoder(w).Encode(f.resource(name, o))
	case http.MethodDelete:
		delete(f.objs, name)
		w.WriteHeader(http.StatusNoContent)
	default:
		apiError(w, http.StatusMethodNotAllowed, r.Method)
	}
}

func (f *fakeGCS) list(w http.ResponseWriter, r *http.Request) {
	prefix, after := r.URL.Query().Get("prefix"), r.URL.Query().Get("pageToken")
	var names []string
	for n := range f.objs {
		if strings.HasPrefix(n, prefix) && n > after {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	resp := map[string]any{"kind": "storage#objects"}
	if len(names) > 2 {
		names = names[:2]
		resp["nextPageToken"] = names[1]
	}
	items := []any{}
	for _, n := range names {
		items = append(items, f.resource(n, f.objs[n]))
	}
	if len(items) > 0 {
		resp["items"] = items
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func TestContractOnFake(t *testing.T) {
	storagetest.Run(t, func(t *testing.T) storage.Store { _, s := newFake(t); return s })
}

// TestContractOnEmulator runs the contract on the fake-gcs-server emulator
// (docker run -p 4443:4443 fsouza/fake-gcs-server -scheme http), when
// TEST_GCS_EMULATOR_URL names it, such as http://localhost:4443.
func TestContractOnEmulator(t *testing.T) {
	endpoint := os.Getenv("TEST_GCS_EMULATOR_URL")
	if endpoint == "" {
		t.Skip("TEST_GCS_EMULATOR_URL not set")
	}
	n := 0
	storagetest.Run(t, func(t *testing.T) storage.Store {
		n++
		bucket := fmt.Sprintf("contract-%d-%d", time.Now().UnixNano(), n)
		body := strings.NewReader(`{"name":"` + bucket + `"}`)
		resp, err := http.Post(endpoint+"/storage/v1/b?project=test", "application/json", body)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("creating bucket %s: %d", bucket, resp.StatusCode)
		}
		s, err := gcs.New(gcs.Config{Bucket: bucket, Endpoint: endpoint, Tokens: gcs.NoTokens{}, TempDir: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		return s
	})
}

func TestRetriesFailuresThatMayPass(t *testing.T) {
	f, s := newFake(t)
	ctx := context.Background()
	f.fail = []int{http.StatusServiceUnavailable, http.StatusTooManyRequests}
	if _, err := s.Put(ctx, "a.txt", strings.NewReader("hello"), storage.PutOptions{ContentType: "text/plain"}); err != nil {
		t.Fatalf("Put after two failures: %v", err)
	}
	if got := f.requests.Load(); got != 3 {
		t.Errorf("requests = %d, want 3", got)
	}
	// The retried upload sent the whole body again.
	f.fail = []int{http.StatusInternalServerError}
	rc, _, err := s.Get(ctx, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	if b, _ := io.ReadAll(rc); string(b) != "hello" {
		t.Errorf("body = %q, want hello", b)
	}
}

func TestGivesUpAfterThreeAttempts(t *testing.T) {
	f, s := newFake(t)
	f.fail = []int{503, 503, 503, 503}
	_, err := s.Stat(context.Background(), "a.txt")
	var apiErr *gcs.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 503 || !strings.Contains(err.Error(), "after 3 attempts") {
		t.Fatalf("Stat = %v, want a 503 after 3 attempts", err)
	}
	if got := f.requests.Load(); got != 3 {
		t.Errorf("requests = %d, want 3", got)
	}
}

func TestDoesNotRetryOtherErrors(t *testing.T) {
	f, s := newFake(t)
	f.fail = []int{http.StatusForbidden}
	_, err := s.Stat(context.Background(), "a.txt")
	var apiErr *gcs.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 403 || apiErr.Message != "injected failure" {
		t.Fatalf("Stat = %v, want GCS's 403 and its message", err)
	}
	if errors.Is(err, storage.ErrNotFound) {
		t.Error("a 403 reads as ErrNotFound")
	}
	if got := f.requests.Load(); got != 1 {
		t.Errorf("requests = %d, want 1", got)
	}
}

func TestStopsWhenTheContextEndsDuringABackoff(t *testing.T) {
	f, s := newFake(t)
	f.fail = []int{503, 503, 503}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := s.Stat(ctx, "a.txt"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Stat = %v, want the context's deadline", err)
	}
}

func TestNeedsAToken(t *testing.T) {
	f := &fakeGCS{bucket: "b-1", objs: map[string]fakeObject{}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	s, err := gcs.New(gcs.Config{Bucket: "b-1", Endpoint: srv.URL, Tokens: failingTokens{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Stat(context.Background(), "a"); err == nil || !strings.Contains(err.Error(), "access token") {
		t.Fatalf("Stat = %v, want an access token error", err)
	}
	if f.requests.Load() != 0 {
		t.Error("a request was sent without a token")
	}
}

func TestGetReadsTheGenerationItDescribes(t *testing.T) {
	f, s := newFake(t)
	ctx := context.Background()
	if _, err := s.Put(ctx, "a.txt", strings.NewReader("one"), storage.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	// The object is replaced between Get's two requests once: Get starts
	// again and returns the new bytes with their own description.
	var replaced atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("alt") == "media" && replaced.CompareAndSwap(false, true) {
			f.mu.Lock()
			o := f.objs["a.txt"]
			f.gen++
			o.data, o.generation, o.contentType = []byte("two!"), f.gen, "text/plain"
			f.objs["a.txt"] = o
			f.mu.Unlock()
		}
		f.ServeHTTP(w, r)
	}))
	defer srv.Close()
	s2, _ := gcs.New(gcs.Config{Bucket: f.bucket, Endpoint: srv.URL, Tokens: staticTokens(testToken)})
	rc, obj, err := s2.Get(ctx, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b, _ := io.ReadAll(rc)
	if string(b) != "two!" || obj.Size != 4 || obj.ContentType != "text/plain" {
		t.Errorf("Get = %q, size %d, type %q; want the new object and its description", b, obj.Size, obj.ContentType)
	}
}

func TestNewChecksTheBucket(t *testing.T) {
	for _, b := range []string{"", "ab", "Upper", "has space", "-start", strings.Repeat("a", 64), "dots.not.allowed"} {
		if _, err := gcs.New(gcs.Config{Bucket: b}); err == nil {
			t.Errorf("New(bucket %q) succeeded", b)
		}
	}
	if _, err := gcs.New(gcs.Config{Bucket: "consultancy-dev-media"}); err != nil {
		t.Errorf("New(consultancy-dev-media): %v", err)
	}
}

func TestMetadataTokens(t *testing.T) {
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Metadata-Flavor") != "Google" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"tok-1","expires_in":3599,"token_type":"Bearer"}`))
	}))
	defer srv.Close()
	m := &gcs.MetadataTokens{URL: srv.URL}
	for range 2 {
		tok, err := m.Token(context.Background())
		if err != nil || tok != "tok-1" {
			t.Fatalf("Token = %q, %v", tok, err)
		}
	}
	if calls.Load() != 1 {
		t.Errorf("metadata server calls = %d, want 1 (the token is kept)", calls.Load())
	}
}

func TestMetadataTokensErrors(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"status":   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) },
		"no token": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"expires_in":10}`)) },
		"not json": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`<html>`)) },
	} {
		srv := httptest.NewServer(handler)
		if _, err := (&gcs.MetadataTokens{URL: srv.URL}).Token(context.Background()); err == nil {
			t.Errorf("%s: Token succeeded", name)
		}
		srv.Close()
	}
	if _, err := (&gcs.MetadataTokens{URL: "http://127.0.0.1:1/token"}).Token(context.Background()); err == nil || !strings.Contains(err.Error(), "storage.Local") {
		t.Errorf("unreachable: %v, want advice to use storage.Local", err)
	}
}

func TestListPagesThroughEverything(t *testing.T) {
	_, s := newFake(t)
	ctx := context.Background()
	var want []string
	for i := range 7 {
		k := fmt.Sprintf("p/%02d.txt", i)
		want = append(want, k)
		if _, err := s.Put(ctx, k, bytes.NewReader([]byte("x")), storage.PutOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	objs, err := s.List(ctx, "p/")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, o := range objs {
		got = append(got, o.Key)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("List = %v, want %v", got, want)
	}
}

func TestMissingBucket(t *testing.T) {
	f, s := newFake(t)
	f.bucket = "another-bucket" // the store's bucket no longer exists
	ctx := context.Background()
	if _, err := s.Put(ctx, "a.txt", strings.NewReader("x"), storage.PutOptions{}); !errors.Is(err, gcs.ErrBucketNotFound) || errors.Is(err, storage.ErrNotFound) {
		t.Errorf("Put = %v, want ErrBucketNotFound, not ErrNotFound", err)
	}
	if _, err := s.List(ctx, ""); !errors.Is(err, gcs.ErrBucketNotFound) {
		t.Errorf("List = %v, want ErrBucketNotFound", err)
	}
}

func TestNewTokenAfterA401(t *testing.T) {
	var issued atomic.Int64
	meta := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := issued.Add(1)
		tok := "revoked"
		if n > 1 {
			tok = testToken
		}
		_, _ = w.Write([]byte(`{"access_token":"` + tok + `","expires_in":3599}`))
	}))
	defer meta.Close()
	f := &fakeGCS{bucket: "b-1", objs: map[string]fakeObject{}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	s, err := gcs.New(gcs.Config{Bucket: "b-1", Endpoint: srv.URL, Tokens: &gcs.MetadataTokens{URL: meta.URL}, TempDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put(context.Background(), "a.txt", strings.NewReader("x"), storage.PutOptions{}); err != nil {
		t.Fatalf("Put after a revoked token: %v", err)
	}
	if issued.Load() != 2 {
		t.Errorf("tokens issued = %d, want 2 (a new one after the 401)", issued.Load())
	}
}
