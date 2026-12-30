package storage_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/3thanHead/consultancy/packages/go/storage"
	"github.com/3thanHead/consultancy/packages/go/storage/storagetest"
)

func newLocal(t *testing.T) *storage.Local {
	t.Helper()
	l, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestLocalContract(t *testing.T) {
	storagetest.Run(t, func(t *testing.T) storage.Store { return newLocal(t) })
}

func TestLocalKeepsObjectsAtTheirKeyPath(t *testing.T) {
	l := newLocal(t)
	if _, err := l.Put(context.Background(), "social/images/a.png", strings.NewReader("png"), storage.PutOptions{ContentType: "image/png"}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(l.Dir(), "social", "images", "a.png"))
	if err != nil || string(b) != "png" {
		t.Fatalf("file at the key's path = %q, %v", b, err)
	}
	tmp, _ := os.ReadDir(filepath.Join(l.Dir(), ".tmp"))
	if len(tmp) != 0 {
		t.Errorf(".tmp holds %d files after a Put, want none", len(tmp))
	}
}

func TestLocalReadsFilesCopiedInByHand(t *testing.T) {
	l := newLocal(t)
	if err := os.WriteFile(filepath.Join(l.Dir(), "by-hand.txt"), []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	obj, err := l.Stat(context.Background(), "by-hand.txt")
	if err != nil || obj.Size != 2 || obj.ContentType != storage.DefaultContentType {
		t.Fatalf("Stat = %+v, %v", obj, err)
	}
	// Hidden files and folders aren't objects.
	if err := os.WriteFile(filepath.Join(l.Dir(), ".DS_Store"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	objs, err := l.List(context.Background(), "")
	if err != nil || len(objs) != 1 || objs[0].Key != "by-hand.txt" {
		t.Fatalf("List = %v, %v; want only by-hand.txt", objs, err)
	}
}

func TestLocalRefusesAnObjectWhereAFolderIs(t *testing.T) {
	l := newLocal(t)
	ctx := context.Background()
	if _, err := l.Put(ctx, "a/b", strings.NewReader("1"), storage.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Put(ctx, "a", strings.NewReader("2"), storage.PutOptions{}); err == nil {
		t.Error(`Put("a") beside "a/b" succeeded, want an error`)
	}
	if _, err := l.Put(ctx, "a/b/c", strings.NewReader("3"), storage.PutOptions{}); err == nil {
		t.Error(`Put("a/b/c") under the object "a/b" succeeded, want an error`)
	}
	if body, err := os.ReadFile(filepath.Join(l.Dir(), "a", "b")); err != nil || string(body) != "1" {
		t.Errorf(`"a/b" = %q, %v; want it untouched`, body, err)
	}
}

func TestLocalDeleteRemovesEmptyFolders(t *testing.T) {
	l := newLocal(t)
	ctx := context.Background()
	if _, err := l.Put(ctx, "x/y/z.txt", strings.NewReader("1"), storage.PutOptions{Metadata: map[string]string{"k": "v"}}); err != nil {
		t.Fatal(err)
	}
	if err := l.Delete(ctx, "x/y/z.txt"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"x", filepath.Join(".meta", "x")} {
		if _, err := os.Stat(filepath.Join(l.Dir(), p)); !os.IsNotExist(err) {
			t.Errorf("%s still exists after the last object in it was deleted", p)
		}
	}
	for _, p := range []string{".meta", ".tmp"} {
		if _, err := os.Stat(filepath.Join(l.Dir(), p)); err != nil {
			t.Errorf("%s was removed: %v", p, err)
		}
	}
}

func TestNewLocalNeedsAFolder(t *testing.T) {
	if _, err := storage.NewLocal(""); err == nil {
		t.Error("NewLocal(\"\") succeeded")
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.NewLocal(file); err == nil {
		t.Error("NewLocal on a file succeeded")
	}
}
