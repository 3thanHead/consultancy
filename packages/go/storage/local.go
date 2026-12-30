package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
)

// Local is a Store in a folder on disk, for `make dev` and tests. Each
// object is a file at its key's path under the folder, so the files can be
// opened as they are (social/images/a.png is <dir>/social/images/a.png). Its
// content type and metadata are kept beside it in <dir>/.meta, and a Put is
// written to <dir>/.tmp first and moved into place, so a reader never sees
// half an object. Keys can't start with '.', so neither folder is a key.
//
// One Local serves one process: it locks against itself, not against
// another process using the same folder.
//
// Unlike a bucket, a folder can't hold both an object "a" and an object
// "a/b": the second Put fails. Keys that end in a file name, as every
// service's do, never meet this.
type Local struct {
	dir string
	mu  sync.RWMutex
}

const (
	localMetaDir = ".meta"
	localTmpDir  = ".tmp"
)

// localMeta is what .meta keeps for an object.
type localMeta struct {
	ContentType string            `json:"content_type"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// NewLocal returns a Store in dir, creating the folder if it's missing.
func NewLocal(dir string) (*Local, error) {
	if dir == "" {
		return nil, errors.New("storage: local folder not set")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("storage: local folder %q: %w", dir, err)
	}
	for _, d := range []string{abs, filepath.Join(abs, localMetaDir), filepath.Join(abs, localTmpDir)} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return nil, fmt.Errorf("storage: local folder: %w", err)
		}
	}
	return &Local{dir: abs}, nil
}

// Dir is the folder the objects are in.
func (l *Local) Dir() string { return l.dir }

func (l *Local) dataPath(key string) string {
	return filepath.Join(l.dir, filepath.FromSlash(key))
}

func (l *Local) metaPath(key string) string {
	return filepath.Join(l.dir, localMetaDir, filepath.FromSlash(key)+".json")
}

// Put implements Store.
func (l *Local) Put(ctx context.Context, key string, r io.Reader, opts PutOptions) (Object, error) {
	contentType, err := CheckPut(key, opts)
	if err != nil {
		return Object{}, err
	}
	if err := ctx.Err(); err != nil {
		return Object{}, err
	}
	// Write the bytes outside the lock: they can take a while.
	tmp, err := os.CreateTemp(filepath.Join(l.dir, localTmpDir), "put-*")
	if err != nil {
		return Object{}, fmt.Errorf("storage: put %q: %w", key, err)
	}
	defer os.Remove(tmp.Name()) // a no-op once it's moved into place
	if _, err := io.Copy(tmp, readerWithContext{ctx, r}); err != nil {
		tmp.Close()
		return Object{}, fmt.Errorf("storage: put %q: %w", key, err)
	}
	if err := tmp.Close(); err != nil {
		return Object{}, fmt.Errorf("storage: put %q: %w", key, err)
	}
	meta, err := json.Marshal(localMeta{ContentType: contentType, Metadata: opts.Metadata})
	if err != nil {
		return Object{}, fmt.Errorf("storage: put %q: %w", key, err)
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	data, metaFile := l.dataPath(key), l.metaPath(key)
	if info, err := os.Stat(data); err == nil && info.IsDir() {
		return Object{}, fmt.Errorf("storage: put %q: the local folder has objects under %q/, so it can't hold an object there too", key, key)
	}
	for _, d := range []string{filepath.Dir(data), filepath.Dir(metaFile)} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return Object{}, fmt.Errorf("storage: put %q: %w (is part of the key an object already?)", key, err)
		}
	}
	// Write the metadata beside its final place, then move the data and the
	// metadata in, in that order: if moving the data fails, the old object
	// keeps its own metadata.
	metaTmp, err := writeTemp(filepath.Dir(metaFile), meta)
	if err != nil {
		return Object{}, fmt.Errorf("storage: put %q: %w", key, err)
	}
	defer os.Remove(metaTmp) // a no-op once it's moved into place
	if err := os.Rename(tmp.Name(), data); err != nil {
		return Object{}, fmt.Errorf("storage: put %q: %w", key, err)
	}
	if err := os.Rename(metaTmp, metaFile); err != nil {
		return Object{}, fmt.Errorf("storage: put %q: the data was stored but not its metadata: %w", key, err)
	}
	return l.stat(key)
}

// Get implements Store.
func (l *Local) Get(ctx context.Context, key string) (io.ReadCloser, Object, error) {
	if err := ValidKey(key); err != nil {
		return nil, Object{}, err
	}
	if err := ctx.Err(); err != nil {
		return nil, Object{}, err
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	obj, err := l.stat(key)
	if err != nil {
		return nil, Object{}, err
	}
	// An open file keeps its bytes even if a later Put replaces the path.
	f, err := os.Open(l.dataPath(key))
	if err != nil {
		return nil, Object{}, notFound(key, err)
	}
	return f, obj, nil
}

// Stat implements Store.
func (l *Local) Stat(ctx context.Context, key string) (Object, error) {
	if err := ValidKey(key); err != nil {
		return Object{}, err
	}
	if err := ctx.Err(); err != nil {
		return Object{}, err
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.stat(key)
}

// stat describes key; the caller holds the lock.
func (l *Local) stat(key string) (Object, error) {
	info, err := os.Stat(l.dataPath(key))
	if err != nil {
		return Object{}, notFound(key, err)
	}
	if !info.Mode().IsRegular() {
		return Object{}, fmt.Errorf("%w: %q", ErrNotFound, key)
	}
	obj := Object{Key: key, Size: info.Size(), ContentType: DefaultContentType, Updated: info.ModTime().UTC()}
	raw, err := os.ReadFile(l.metaPath(key))
	switch {
	case err == nil:
		var m localMeta
		if err := json.Unmarshal(raw, &m); err != nil {
			return Object{}, fmt.Errorf("storage: metadata of %q: %w", key, err)
		}
		if m.ContentType != "" {
			obj.ContentType = m.ContentType
		}
		obj.Metadata = m.Metadata
	case !errors.Is(err, fs.ErrNotExist):
		// A file copied into the folder by hand has no metadata; that's fine.
		return Object{}, fmt.Errorf("storage: metadata of %q: %w", key, err)
	}
	return obj, nil
}

// Delete implements Store.
func (l *Local) Delete(ctx context.Context, key string) error {
	if err := ValidKey(key); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, err := l.stat(key); err != nil {
		return err
	}
	if err := os.Remove(l.dataPath(key)); err != nil {
		return fmt.Errorf("storage: delete %q: %w", key, err)
	}
	if err := os.Remove(l.metaPath(key)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("storage: delete %q: %w", key, err)
	}
	// Remove the folders the key leaves empty, so another object can take
	// their name.
	l.pruneDirs(filepath.Dir(l.dataPath(key)), l.dir)
	l.pruneDirs(filepath.Dir(l.metaPath(key)), filepath.Join(l.dir, localMetaDir))
	return nil
}

// pruneDirs removes dir and its parents up to (not including) stop while
// they're empty.
func (l *Local) pruneDirs(dir, stop string) {
	for dir != stop && strings.HasPrefix(dir, stop+string(filepath.Separator)) {
		if os.Remove(dir) != nil { // not empty, or gone
			return
		}
		dir = filepath.Dir(dir)
	}
}

// List implements Store.
func (l *Local) List(ctx context.Context, prefix string) ([]Object, error) {
	if err := ValidPrefix(prefix); err != nil {
		return nil, err
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	var objs []Object
	err := filepath.WalkDir(l.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(l.dir, path)
		if err != nil {
			return err
		}
		key := filepath.ToSlash(rel)
		if d.IsDir() {
			if path != l.dir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir // .meta, .tmp, and anything hidden
			}
			return nil
		}
		if !d.Type().IsRegular() || !strings.HasPrefix(key, prefix) || ValidKey(key) != nil {
			return nil
		}
		obj, err := l.stat(key)
		if err != nil {
			return err
		}
		objs = append(objs, obj)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("storage: list %q: %w", prefix, err)
	}
	sort.Slice(objs, func(i, j int) bool { return objs[i].Key < objs[j].Key })
	return objs, nil
}

// notFound turns a missing file into ErrNotFound.
func notFound(key string, err error) error {
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return fmt.Errorf("%w: %q", ErrNotFound, key)
	}
	return fmt.Errorf("storage: %q: %w", key, err)
}

// writeTemp writes data to a new temporary file in dir and returns its path.
func writeTemp(dir string, data []byte) (string, error) {
	tmp, err := os.CreateTemp(dir, ".write-*")
	if err != nil {
		return "", err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return "", err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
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
