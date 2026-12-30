// Package storagetest is the contract every storage.Store passes: put, get,
// stat, delete and list behave the same on every backend. Run it from each
// backend's tests with a function that returns a new, empty store.
package storagetest

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/3thanHead/consultancy/packages/go/storage"
)

// Run checks newStore's stores against the contract. newStore returns a new,
// empty store each time it's called.
func Run(t *testing.T, newStore func(t *testing.T) storage.Store) {
	t.Helper()
	tests := []struct {
		name string
		run  func(t *testing.T, s storage.Store)
	}{
		{"PutThenGet", putThenGet},
		{"DefaultContentType", defaultContentType},
		{"PutReplaces", putReplaces},
		{"Missing", missing},
		{"Delete", deleteObject},
		{"List", list},
		{"InvalidKeys", invalidKeys},
		{"InvalidMetadata", invalidMetadata},
		{"InvalidContentType", invalidContentType},
		{"LargeObject", largeObject},
		{"EmptyObject", emptyObject},
		{"UnusualKeys", unusualKeys},
		{"CanceledContext", canceledContext},
		{"DeleteThenReuse", deleteThenReuse},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { tc.run(t, newStore(t)) })
	}
}

func put(t *testing.T, s storage.Store, key, body string, opts storage.PutOptions) storage.Object {
	t.Helper()
	obj, err := s.Put(context.Background(), key, strings.NewReader(body), opts)
	if err != nil {
		t.Fatalf("Put(%q): %v", key, err)
	}
	return obj
}

func get(t *testing.T, s storage.Store, key string) (string, storage.Object) {
	t.Helper()
	rc, obj, err := s.Get(context.Background(), key)
	if err != nil {
		t.Fatalf("Get(%q): %v", key, err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("Get(%q): read: %v", key, err)
	}
	return string(b), obj
}

func putThenGet(t *testing.T, s storage.Store) {
	before := time.Now().Add(-time.Minute)
	md := map[string]string{"ai_generated": "true", "prompt": "a lighthouse at dawn, ünïcode"}
	obj := put(t, s, "social/images/a.png", "png bytes", storage.PutOptions{ContentType: "image/png", Metadata: md})
	want := storage.Object{Key: "social/images/a.png", Size: 9, ContentType: "image/png", Metadata: md}
	checkObject(t, "Put", obj, want, before)

	body, got := get(t, s, "social/images/a.png")
	if body != "png bytes" {
		t.Errorf("Get body = %q, want %q", body, "png bytes")
	}
	checkObject(t, "Get", got, want, before)

	st, err := s.Stat(context.Background(), "social/images/a.png")
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	checkObject(t, "Stat", st, want, before)
}

func checkObject(t *testing.T, op string, got, want storage.Object, after time.Time) {
	t.Helper()
	if got.Key != want.Key || got.Size != want.Size || got.ContentType != want.ContentType {
		t.Errorf("%s = {key %q, size %d, type %q}, want {key %q, size %d, type %q}",
			op, got.Key, got.Size, got.ContentType, want.Key, want.Size, want.ContentType)
	}
	if len(got.Metadata) != len(want.Metadata) {
		t.Errorf("%s metadata = %v, want %v", op, got.Metadata, want.Metadata)
	}
	for k, v := range want.Metadata {
		if got.Metadata[k] != v {
			t.Errorf("%s metadata[%q] = %q, want %q", op, k, got.Metadata[k], v)
		}
	}
	if got.Updated.Before(after) || got.Updated.After(time.Now().Add(time.Minute)) {
		t.Errorf("%s updated = %v, want about now", op, got.Updated)
	}
}

func defaultContentType(t *testing.T, s storage.Store) {
	obj := put(t, s, "a.bin", "x", storage.PutOptions{})
	if obj.ContentType != storage.DefaultContentType {
		t.Errorf("content type = %q, want %q", obj.ContentType, storage.DefaultContentType)
	}
	if len(obj.Metadata) != 0 {
		t.Errorf("metadata = %v, want none", obj.Metadata)
	}
}

func putReplaces(t *testing.T, s storage.Store) {
	put(t, s, "doc.txt", "first", storage.PutOptions{ContentType: "text/plain", Metadata: map[string]string{"v": "1"}})
	put(t, s, "doc.txt", "second, longer", storage.PutOptions{ContentType: "text/markdown"})
	body, obj := get(t, s, "doc.txt")
	if body != "second, longer" || obj.Size != int64(len(body)) || obj.ContentType != "text/markdown" {
		t.Errorf("after replace: body %q, size %d, type %q", body, obj.Size, obj.ContentType)
	}
	if len(obj.Metadata) != 0 {
		t.Errorf("after replace: metadata = %v, want the old metadata gone", obj.Metadata)
	}
}

func missing(t *testing.T, s storage.Store) {
	ctx := context.Background()
	put(t, s, "here/a.txt", "x", storage.PutOptions{})
	for _, key := range []string{"nope.txt", "here", "here/a.txt/b", "here/b.txt"} {
		if _, _, err := s.Get(ctx, key); !errors.Is(err, storage.ErrNotFound) {
			t.Errorf("Get(%q) = %v, want ErrNotFound", key, err)
		}
		if _, err := s.Stat(ctx, key); !errors.Is(err, storage.ErrNotFound) {
			t.Errorf("Stat(%q) = %v, want ErrNotFound", key, err)
		}
		if err := s.Delete(ctx, key); !errors.Is(err, storage.ErrNotFound) {
			t.Errorf("Delete(%q) = %v, want ErrNotFound", key, err)
		}
	}
}

func deleteObject(t *testing.T, s storage.Store) {
	ctx := context.Background()
	put(t, s, "x/one.txt", "1", storage.PutOptions{Metadata: map[string]string{"k": "v"}})
	put(t, s, "x/two.txt", "2", storage.PutOptions{})
	if err := s.Delete(ctx, "x/one.txt"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := s.Stat(ctx, "x/one.txt"); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("Stat after Delete = %v, want ErrNotFound", err)
	}
	if body, _ := get(t, s, "x/two.txt"); body != "2" {
		t.Errorf("the other object = %q, want it kept", body)
	}
	if err := s.Delete(ctx, "x/one.txt"); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("second Delete = %v, want ErrNotFound", err)
	}
}

func list(t *testing.T, s storage.Store) {
	ctx := context.Background()
	if objs, err := s.List(ctx, ""); err != nil || len(objs) != 0 {
		t.Fatalf("List of an empty store = %v, %v; want nothing", objs, err)
	}
	for _, k := range []string{"b/2.txt", "a/1.txt", "a/sub/3.txt", "ab.txt", "c.txt"} {
		put(t, s, k, k, storage.PutOptions{ContentType: "text/plain"})
	}
	cases := map[string][]string{
		"":      {"a/1.txt", "a/sub/3.txt", "ab.txt", "b/2.txt", "c.txt"},
		"a/":    {"a/1.txt", "a/sub/3.txt"},
		"a":     {"a/1.txt", "a/sub/3.txt", "ab.txt"},
		"a/sub": {"a/sub/3.txt"},
		"zzz/":  nil,
	}
	for prefix, want := range cases {
		objs, err := s.List(ctx, prefix)
		if err != nil {
			t.Errorf("List(%q): %v", prefix, err)
			continue
		}
		var got []string
		for _, o := range objs {
			got = append(got, o.Key)
			if o.Size != int64(len(o.Key)) || o.ContentType != "text/plain" {
				t.Errorf("List(%q): %q has size %d, type %q", prefix, o.Key, o.Size, o.ContentType)
			}
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("List(%q) = %v, want %v", prefix, got, want)
		}
	}
	if _, err := s.List(ctx, "../"); !errors.Is(err, storage.ErrInvalidKey) {
		t.Errorf("List(../) = %v, want ErrInvalidKey", err)
	}
}

var badKeys = []string{
	"", "/a", "a/", "a//b", "../a", "a/../b", "./a", ".hidden", "a/.meta", `a\b`, "a\x00b", "a\nb",
	strings.Repeat("k", storage.MaxKeyLength+1), "bad\xffutf8",
}

func invalidKeys(t *testing.T, s storage.Store) {
	ctx := context.Background()
	for _, key := range badKeys {
		if _, err := s.Put(ctx, key, strings.NewReader("x"), storage.PutOptions{}); !errors.Is(err, storage.ErrInvalidKey) {
			t.Errorf("Put(%q) = %v, want ErrInvalidKey", key, err)
		}
		if _, _, err := s.Get(ctx, key); !errors.Is(err, storage.ErrInvalidKey) {
			t.Errorf("Get(%q) = %v, want ErrInvalidKey", key, err)
		}
		if _, err := s.Stat(ctx, key); !errors.Is(err, storage.ErrInvalidKey) {
			t.Errorf("Stat(%q) = %v, want ErrInvalidKey", key, err)
		}
		if err := s.Delete(ctx, key); !errors.Is(err, storage.ErrInvalidKey) {
			t.Errorf("Delete(%q) = %v, want ErrInvalidKey", key, err)
		}
	}
	if objs, err := s.List(ctx, ""); err != nil || len(objs) != 0 {
		t.Errorf("after bad keys, List = %v, %v; want nothing stored", objs, err)
	}
}

func invalidMetadata(t *testing.T, s storage.Store) {
	many := map[string]string{}
	for i := range storage.MaxMetadataEntries + 1 {
		many[strings.Repeat("k", i+1)] = "v"
	}
	for _, md := range []map[string]string{
		{"Upper": "v"}, {"has space": "v"}, {"": "v"}, {"k": "line\nbreak"},
		{"k": strings.Repeat("v", storage.MaxMetadataValueLen+1)}, many,
	} {
		if _, err := s.Put(context.Background(), "m.txt", strings.NewReader("x"), storage.PutOptions{Metadata: md}); !errors.Is(err, storage.ErrInvalidMetadata) {
			t.Errorf("Put with metadata %.40v = %v, want ErrInvalidMetadata", md, err)
		}
	}
	if _, err := s.Stat(context.Background(), "m.txt"); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("Stat after bad metadata = %v, want nothing stored", err)
	}
}

func invalidContentType(t *testing.T, s storage.Store) {
	for _, ct := range []string{"image/png\r\nX-Injected: 1", "text/plain\n", "not a type", "image/", strings.Repeat("a", storage.MaxContentTypeLen) + "/b"} {
		if _, err := s.Put(context.Background(), "ct.txt", strings.NewReader("x"), storage.PutOptions{ContentType: ct}); !errors.Is(err, storage.ErrInvalidContentType) {
			t.Errorf("Put with content type %.40q = %v, want ErrInvalidContentType", ct, err)
		}
	}
	if _, err := s.Stat(context.Background(), "ct.txt"); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("Stat after bad content types = %v, want nothing stored", err)
	}
	obj := put(t, s, "ct.txt", "x", storage.PutOptions{ContentType: "text/plain; charset=utf-8"})
	if obj.ContentType != "text/plain; charset=utf-8" {
		t.Errorf("content type = %q, want it kept with its parameter", obj.ContentType)
	}
}

func largeObject(t *testing.T, s storage.Store) {
	data := bytes.Repeat([]byte("0123456789abcdef"), 512*1024) // 8 MiB
	if _, err := s.Put(context.Background(), "big.bin", bytes.NewReader(data), storage.PutOptions{ContentType: "video/mp4"}); err != nil {
		t.Fatalf("Put: %v", err)
	}
	rc, obj, err := s.Get(context.Background(), "big.bin")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	defer rc.Close()
	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if obj.Size != int64(len(data)) || !bytes.Equal(got, data) {
		t.Errorf("got %d bytes (size %d), want the %d put", len(got), obj.Size, len(data))
	}
}

func emptyObject(t *testing.T, s storage.Store) {
	put(t, s, "empty.txt", "", storage.PutOptions{ContentType: "text/plain"})
	body, obj := get(t, s, "empty.txt")
	if body != "" || obj.Size != 0 {
		t.Errorf("empty object = %q, size %d", body, obj.Size)
	}
}

func unusualKeys(t *testing.T, s storage.Store) {
	for _, key := range []string{"with space/and+plus&amp=1?.txt", "ünïcödé/日本.png", "percent%2Fslash.txt", "#hash.txt", "a.b.c/d-e_f~g"} {
		put(t, s, key, key, storage.PutOptions{})
		if body, obj := get(t, s, key); body != key || obj.Key != key {
			t.Errorf("Get(%q) = %q (key %q)", key, body, obj.Key)
		}
		objs, err := s.List(context.Background(), key)
		if err != nil || len(objs) != 1 || objs[0].Key != key {
			t.Errorf("List(%q) = %v, %v", key, objs, err)
		}
	}
}

func canceledContext(t *testing.T, s storage.Store) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Put(ctx, "c.txt", strings.NewReader("x"), storage.PutOptions{}); !errors.Is(err, context.Canceled) {
		t.Errorf("Put with a canceled context = %v, want context.Canceled", err)
	}
	if _, err := s.Stat(context.Background(), "c.txt"); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("after a canceled Put, Stat = %v, want nothing stored", err)
	}
	if _, _, err := s.Get(ctx, "c.txt"); !errors.Is(err, context.Canceled) {
		t.Errorf("Get with a canceled context = %v, want context.Canceled", err)
	}
	if _, err := s.List(ctx, ""); !errors.Is(err, context.Canceled) {
		t.Errorf("List with a canceled context = %v, want context.Canceled", err)
	}
}

func deleteThenReuse(t *testing.T, s storage.Store) {
	// Once "a/b" is gone, "a" can be an object of its own.
	put(t, s, "a/b", "1", storage.PutOptions{})
	if err := s.Delete(context.Background(), "a/b"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	put(t, s, "a", "2", storage.PutOptions{})
	if body, _ := get(t, s, "a"); body != "2" {
		t.Errorf("Get(a) = %q, want 2", body)
	}
}
