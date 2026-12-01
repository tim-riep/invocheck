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
	"strings"
	"syscall"
	"time"
)

// FS is the filesystem provider: objects are files below a root
// directory. Keys are checked by CleanKey and every access goes through
// an os.Root, so neither a key nor a symbolic link below the root reaches
// a file outside it.
type FS struct {
	root *os.Root
	dir  string
	// NoSync skips the sync of each object to the disk before its
	// rename: for the job buffer, whose files live a day and are written
	// on every check, where a crash costs the jobs in flight anyway. The
	// archive keeps the sync.
	NoSync bool
}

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
	tmp := tempName(dir)
	var w *os.File
	// A Delete of the last object of a sibling removes the parents it
	// emptied, and may remove a directory made here before the
	// temporary file is in it: then again (AL2). Once the file is in
	// it, the directory is not empty and stays.
	for try := 0; ; try++ {
		if dir != "." {
			err = f.root.MkdirAll(dir, 0o700)
		}
		if err == nil {
			w, err = f.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		}
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrNotExist) || try == 9 {
			return fmt.Errorf("blob: fs: %w", err)
		}
	}
	n, err := io.Copy(w, ctxReader{ctx, r})
	if err == nil && size >= 0 && n != size {
		err = fmt.Errorf("blob: fs: %s: wrote %d bytes, expected %d", key, n, size)
	}
	if err == nil && !f.NoSync {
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

// List walks the directory of the prefix, one directory read at a time
// in key order, so the memory stays with the deepest path's directories,
// not the number of objects (AI2). A directory removed meanwhile (by a
// Delete during the listing) is skipped.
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
		fsys := f.root.FS()
		stop := false
		var walk func(dir string) error
		walk = func(dir string) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			entries, err := fs.ReadDir(fsys, dir)
			if err != nil {
				// Gone, or an object where the prefix has a directory:
				// nothing below it, as with S3.
				if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
					return nil
				}
				return err
			}
			sortEntries(entries, func(e fs.DirEntry) (string, bool) { return e.Name(), e.IsDir() })
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), ".") {
					continue
				}
				k := e.Name()
				if dir != "." {
					k = dir + "/" + k
				}
				// A name no key can have (a backslash, a control
				// character, not UTF-8) is not one of ours, as with
				// S3: its key could not be deleted or read (AJ3).
				if checkPath(k) != nil {
					continue
				}
				switch {
				case e.IsDir():
					if strings.HasPrefix(k+"/", prefix) || strings.HasPrefix(prefix, k+"/") {
						if err := walk(k); err != nil || stop {
							return err
						}
					}
				case e.Type().IsRegular() && strings.HasPrefix(k, prefix):
					info, err := e.Info()
					if err != nil {
						if errors.Is(err, fs.ErrNotExist) { // deleted meanwhile
							continue
						}
						return err
					}
					if !yield(Object{Key: k, Size: info.Size(), Modified: info.ModTime().UTC()}, nil) {
						stop = true
						return nil
					}
				}
			}
			return nil
		}
		if err := walk(start); err != nil && !stop {
			yield(Object{}, fmt.Errorf("blob: fs: %w", err))
		}
	}
}

// RemoveTemps implements TempRemover: it walks the directories of the
// prefix as List does.
func (f *FS) RemoveTemps(ctx context.Context, prefix string, before time.Time) (int, error) {
	prefix, err := CleanPrefix(prefix)
	if err != nil {
		return 0, err
	}
	start := "."
	if i := strings.LastIndexByte(prefix, '/'); i > 0 {
		start = prefix[:i]
	}
	fsys := f.root.FS()
	n := 0
	var walk func(dir string) error
	walk = func(dir string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := fs.ReadDir(fsys, dir)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
				return nil
			}
			return err
		}
		removed := false
		for _, e := range entries {
			k := e.Name()
			if dir != "." {
				k = dir + "/" + k
			}
			switch {
			case e.IsDir():
				if strings.HasPrefix(e.Name(), ".") || checkPath(k) != nil {
					continue
				}
				if strings.HasPrefix(k+"/", prefix) || strings.HasPrefix(prefix, k+"/") {
					if err := walk(k); err != nil {
						return err
					}
				}
			case e.Type().IsRegular() && strings.HasPrefix(k, prefix):
				info, err := e.Info()
				if err != nil {
					if errors.Is(err, fs.ErrNotExist) {
						continue
					}
					return err
				}
				if !tempOf(e.Name(), info.ModTime(), before) {
					continue
				}
				if err := f.root.Remove(k); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return err
				}
				n++
				removed = true
			}
		}
		if removed {
			for d := dir; d != "."; d = path.Dir(d) {
				if f.root.Remove(d) != nil {
					break
				}
			}
		}
		return nil
	}
	if err := walk(start); err != nil {
		return n, fmt.Errorf("blob: fs: %w", err)
	}
	return n, nil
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

var (
	_ Store       = (*FS)(nil)
	_ TempRemover = (*FS)(nil)
)
