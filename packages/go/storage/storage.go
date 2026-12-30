// Package storage is one API for files (objects) that services keep: images
// and clips an agent makes, uploaded documents, exports. A Store puts, gets,
// deletes and lists objects by key. Local keeps them in a folder, for
// `make dev` and tests; the gcs package keeps them in a Google Cloud Storage
// bucket, in the cloud. Both pass the same contract tests (storagetest).
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Store keeps objects by key. Keys are slash-separated paths such as
// "social/images/2026/12/abc.png" (see ValidKey). Every method returns
// ErrInvalidKey for a bad key, and Get, Stat and Delete return ErrNotFound
// for a key with no object.
type Store interface {
	// Put stores r's bytes under key, replacing any object there. The object
	// is visible to Get only once it is whole.
	Put(ctx context.Context, key string, r io.Reader, opts PutOptions) (Object, error)
	// Get opens the object at key. The caller closes the reader.
	Get(ctx context.Context, key string) (io.ReadCloser, Object, error)
	// Stat describes the object at key without reading it.
	Stat(ctx context.Context, key string) (Object, error)
	// Delete removes the object at key.
	Delete(ctx context.Context, key string) error
	// List describes the objects whose keys start with prefix, sorted by key.
	// An empty prefix lists every object.
	List(ctx context.Context, prefix string) ([]Object, error)
}

// PutOptions describes an object being stored.
type PutOptions struct {
	// ContentType is the object's media type, such as "image/png". Empty
	// means "application/octet-stream".
	ContentType string
	// Metadata is kept with the object, such as {"ai_generated": "true"}.
	// Keys are lower case letters, digits, '-' and '_' (see ValidMetadata).
	Metadata map[string]string
}

// Object describes a stored object.
type Object struct {
	Key         string            `json:"key"`
	Size        int64             `json:"size"`
	ContentType string            `json:"content_type"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	Updated     time.Time         `json:"updated"`
}

// DefaultContentType is the content type of an object stored without one.
const DefaultContentType = "application/octet-stream"

var (
	// ErrNotFound means there is no object at the key.
	ErrNotFound = errors.New("storage: object not found")
	// ErrInvalidKey means the key isn't allowed (see ValidKey).
	ErrInvalidKey = errors.New("storage: invalid key")
	// ErrInvalidMetadata means a metadata key or value isn't allowed (see
	// ValidMetadata).
	ErrInvalidMetadata = errors.New("storage: invalid metadata")
	// ErrInvalidContentType means the content type isn't a well-formed
	// media type (see CheckPut).
	ErrInvalidContentType = errors.New("storage: invalid content type")
)

// MaxKeyLength is the longest key, in bytes. GCS allows 1024.
const MaxKeyLength = 1024

// ValidKey checks a key: 1 to MaxKeyLength bytes of UTF-8, slash-separated
// segments that are each non-empty, none starting with '.', with no
// backslashes or control characters. So a key can't climb out of a local
// folder ("../x"), name a hidden file, or mean different things on different
// backends ("a//b", "/a").
func ValidKey(key string) error {
	if key == "" || len(key) > MaxKeyLength || !utf8.ValidString(key) {
		return fmt.Errorf("%w: %q must be 1 to %d bytes of UTF-8", ErrInvalidKey, key, MaxKeyLength)
	}
	for _, r := range key {
		if r == '\\' || unicode.IsControl(r) {
			return fmt.Errorf("%w: %q has a backslash or control character", ErrInvalidKey, key)
		}
	}
	for _, seg := range strings.Split(key, "/") {
		if seg == "" || strings.HasPrefix(seg, ".") {
			return fmt.Errorf("%w: %q has an empty segment or one starting with '.'", ErrInvalidKey, key)
		}
	}
	return nil
}

// ValidPrefix checks a List prefix: empty, or a key, or a key followed by a
// slash.
func ValidPrefix(prefix string) error {
	if prefix == "" {
		return nil
	}
	if err := ValidKey(strings.TrimSuffix(prefix, "/")); err != nil {
		return fmt.Errorf("%w (prefix)", err)
	}
	return nil
}

// Limits on metadata, well inside GCS's 8 KiB for all custom metadata.
const (
	MaxMetadataEntries  = 32
	MaxMetadataKeyLen   = 64
	MaxMetadataValueLen = 1024
)

// ValidMetadata checks metadata: at most MaxMetadataEntries entries, keys of
// lower case ASCII letters, digits, '-' and '_' (GCS lower-cases keys, so
// mixed case wouldn't survive), and values of printable UTF-8.
func ValidMetadata(md map[string]string) error {
	if len(md) > MaxMetadataEntries {
		return fmt.Errorf("%w: more than %d entries", ErrInvalidMetadata, MaxMetadataEntries)
	}
	for k, v := range md {
		if k == "" || len(k) > MaxMetadataKeyLen {
			return fmt.Errorf("%w: key %q must be 1 to %d bytes", ErrInvalidMetadata, k, MaxMetadataKeyLen)
		}
		for _, r := range k {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
				return fmt.Errorf("%w: key %q must be lower case letters, digits, '-' or '_'", ErrInvalidMetadata, k)
			}
		}
		if len(v) > MaxMetadataValueLen || !utf8.ValidString(v) {
			return fmt.Errorf("%w: value of %q must be at most %d bytes of UTF-8", ErrInvalidMetadata, k, MaxMetadataValueLen)
		}
		for _, r := range v {
			if unicode.IsControl(r) {
				return fmt.Errorf("%w: value of %q has a control character", ErrInvalidMetadata, k)
			}
		}
	}
	return nil
}

// CheckPut validates a Put's key and options, and returns the content type
// to store. Every backend calls it first.
func CheckPut(key string, opts PutOptions) (string, error) {
	if err := ValidKey(key); err != nil {
		return "", err
	}
	if err := ValidMetadata(opts.Metadata); err != nil {
		return "", err
	}
	if opts.ContentType == "" {
		return DefaultContentType, nil
	}
	// A content type goes into a request header on GCS, so it must be a
	// well-formed media type: no line breaks or other control characters.
	if strings.ContainsFunc(opts.ContentType, unicode.IsControl) || len(opts.ContentType) > MaxContentTypeLen {
		return "", fmt.Errorf("%w: %q", ErrInvalidContentType, opts.ContentType)
	}
	if _, _, err := mime.ParseMediaType(opts.ContentType); err != nil {
		return "", fmt.Errorf("%w: %q: %v", ErrInvalidContentType, opts.ContentType, err)
	}
	return opts.ContentType, nil
}

// MaxContentTypeLen is the longest content type.
const MaxContentTypeLen = 256
