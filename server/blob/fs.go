package blob

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"os"
	"path"
	"sort"
	"strings"
	"sync/atomic"
)

// FS is the filesystem provider: objects are files below a root
// directory. Keys are checked by CleanKey and every access goes through
// an os.Root, so neither a key nor a symbolic link below the root reaches
// a file outside it.
type FS struct {
	root *os.Root
	dir  string
}

var tmpSeq atomic.Uint64

// NewFS opens (and creates, mode 0700) the root directory dir.
func NewFS(dir string) (*FS, error) {
	if dir == "" {
		return nil, errors.New("blob: fs: the root is empty")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("blob: fs: %w", err)
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("blob: fs: %w", err)
	}
	return &FS{root: r, dir: dir}, nil
}

// Dir is the root directory.
func (f *FS) Dir() string { return f.dir }

// Put writes the object to a temporary file next to it and renames it in
// place, so a reader never sees half an object.
func (f *FS) Put(ctx context.Context, key string, r io.Reader, size int64) error {
	key, err := CleanKey(key)
	if err != nil {
		return err
	}
	dir := path.Dir(key)
	if dir != "." {
		if err := f.root.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("blob: fs: %w", err)
		}
	}
	tmp := path.Join(dir, fmt.Sprintf(".tmp-%d-%d", os.Getpid(), tmpSeq.Add(1)))
	w, err := f.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("blob: fs: %w", err)
	}
	n, err := io.Copy(w, ctxReader{ctx, r})
	if err == nil && size >= 0 && n != size {
		err = fmt.Errorf("blob: fs: %s: wrote %d bytes, expected %d", key, n, size)
	}
	if err == nil {
		err = w.Sync()
	}
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = f.root.Rename(tmp, key)
	}
	if err != nil {
		f.root.Remove(tmp)
		return err
	}
	return nil
}

// Get opens the object.
func (f *FS) Get(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	key, err := CleanKey(key)
	if err != nil {
		return nil, 0, err
	}
	r, err := f.root.Open(key)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, ErrNotFound
	}
	if err != nil {
		return nil, 0, fmt.Errorf("blob: fs: %w", err)
	}
	st, err := r.Stat()
	if err != nil || !st.Mode().IsRegular() {
		r.Close()
		return nil, 0, ErrNotFound
	}
	return r, st.Size(), nil
}

// Delete removes the object and the directories it leaves empty.
func (f *FS) Delete(ctx context.Context, key string) error {
	key, err := CleanKey(key)
	if err != nil {
		return err
	}
	if err := f.root.Remove(key); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("blob: fs: %w", err)
	}
	// Remove fails on a directory that is not empty, which ends the walk
	// up.
	for dir := path.Dir(key); dir != "."; dir = path.Dir(dir) {
		if f.root.Remove(dir) != nil {
			break
		}
	}
	return nil
}

// List walks the directory of the prefix.
func (f *FS) List(ctx context.Context, prefix string) iter.Seq2[Object, error] {
	return func(yield func(Object, error) bool) {
		prefix, err := CleanPrefix(prefix)
		if err != nil {
			yield(Object{}, err)
			return
		}
		// Start at the deepest directory the prefix names in full.
		start := "."
		if i := strings.LastIndexByte(prefix, '/'); i > 0 {
			start = prefix[:i]
		}
		var objs []Object
		err = fs.WalkDir(f.root.FS(), start, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) && p == start {
					return fs.SkipAll
				}
				return err
			}
			if cerr := ctx.Err(); cerr != nil {
				return cerr
			}
			if strings.HasPrefix(d.Name(), ".") && p != "." {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				// Skip directories that cannot hold a key with the prefix.
				if p != "." && !strings.HasPrefix(p+"/", prefix) && !strings.HasPrefix(prefix, p+"/") {
					return fs.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() || !strings.HasPrefix(p, prefix) {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) { // deleted meanwhile
					return nil
				}
				return err
			}
			objs = append(objs, Object{Key: p, Size: info.Size(), Modified: info.ModTime().UTC()})
			return nil
		})
		sort.Slice(objs, func(i, j int) bool { return objs[i].Key < objs[j].Key })
		for _, o := range objs {
			if !yield(o, nil) {
				return
			}
		}
		if err != nil {
			yield(Object{}, fmt.Errorf("blob: fs: %w", err))
		}
	}
}

// Close closes the root.
func (f *FS) Close() error { return f.root.Close() }

// ctxReader stops a copy when its context is done.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

var _ Store = (*FS)(nil)
