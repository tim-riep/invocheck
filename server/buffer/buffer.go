// Package buffer keeps the files of the jobs (the input and the reports)
// for the buffer TTL, in a blob provider (HA milestone H3): every job has
// the objects {tenant slug}/{job id}/{file}. The default is the fs
// provider in data_dir/buffer, the layout of the directories before H3;
// several gateways share one buffer in a provider of buffer.provider (S3,
// SFTP or a shared fs volume), so a job made on one gateway is read on
// another.
//
// The jobs manager writes and removes the files; the API, the panels, the
// callbacks and the retention (archive, export, tenant deletion) read
// them through the same Buffer.
package buffer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/seal"
)

// Buffer is the job buffer.
type Buffer struct {
	s blob.Store
	// keys seal the files (with the tenant's data key) when set.
	keys *seal.Keys
	// dir is the root of an fs provider, "" for another.
	dir string
}

// New returns the buffer in s; with keys, the files are sealed with the
// tenant's data key, as the archive's objects are. Files stored in the
// clear before are read as they are.
func New(s blob.Store, keys *seal.Keys) *Buffer {
	b := &Buffer{s: s, keys: keys}
	if f, ok := s.(*blob.FS); ok {
		b.dir = f.Dir()
	}
	return b
}

// OpenDir returns the buffer in the directory dir (data_dir/buffer), in
// the clear and without a sync of each file.
func OpenDir(dir string) (*Buffer, error) {
	f, err := blob.NewFS(dir)
	if err != nil {
		return nil, err
	}
	f.NoSync = true
	return New(f, nil), nil
}

// Dir is the directory of an fs buffer, "" for another provider.
func (b *Buffer) Dir() string { return b.dir }

// Store is the provider of the buffer.
func (b *Buffer) Store() blob.Store { return b.s }

// Sealed reports whether new files are sealed.
func (b *Buffer) Sealed() bool { return b.keys != nil }

// Close closes the provider.
func (b *Buffer) Close() error { return b.s.Close() }

// Prefix is the prefix of the objects of a job.
func Prefix(slug, id string) string { return slug + "/" + id + "/" }

// ErrNotFound is the error of Open for a file that is not in the buffer.
// It matches fs.ErrNotExist and blob.ErrNotFound too.
var ErrNotFound error = notFound{}

type notFound struct{}

func (notFound) Error() string { return "buffer: the file is not in the buffer" }
func (notFound) Is(target error) bool {
	return target == fs.ErrNotExist || target == blob.ErrNotFound
}

// Write stores the files of the job. A failure leaves some of them
// stored: the caller removes the job's files.
func (b *Buffer) Write(ctx context.Context, tenantID int64, slug, id string, files map[string][]byte) error {
	for name, data := range files {
		key := Prefix(slug, id) + name
		var err error
		if b.keys != nil {
			_, err = b.keys.Put(ctx, b.s, tenantID, key, bytes.NewReader(data), int64(len(data)))
		} else {
			_, err = seal.PutPlain(ctx, b.s, key, bytes.NewReader(data), int64(len(data)))
		}
		if err != nil {
			return fmt.Errorf("buffer: %s: %w", key, err)
		}
	}
	return nil
}

// Open opens a file of the job and returns a reader of it with its size
// (of the plaintext). ErrNotFound if it is not in the buffer.
func (b *Buffer) Open(ctx context.Context, tenantID int64, slug, id, name string) (io.ReadCloser, int64, error) {
	rc, n, _, err := seal.Open(ctx, b.keys, b.s, tenantID, Prefix(slug, id)+name)
	if errors.Is(err, blob.ErrNotFound) {
		return nil, 0, ErrNotFound
	}
	return rc, n, err
}

// ReadFile reads a whole file of the job.
func (b *Buffer) ReadFile(ctx context.Context, tenantID int64, slug, id, name string) ([]byte, error) {
	rc, _, err := b.Open(ctx, tenantID, slug, id, name)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

// Remove removes the files of the job; none is no error.
func (b *Buffer) Remove(ctx context.Context, slug, id string) error {
	return b.removePrefix(ctx, Prefix(slug, id))
}

// RemoveTenant removes the files of every job of the tenant.
func (b *Buffer) RemoveTenant(ctx context.Context, slug string) error {
	return b.removePrefix(ctx, slug+"/")
}

func (b *Buffer) removePrefix(ctx context.Context, prefix string) error {
	if _, err := blob.CleanPrefix(prefix); err != nil {
		return err
	}
	if b.dir != "" {
		// The directory at once, with what a crashed write left in it.
		return os.RemoveAll(filepath.Join(b.dir, filepath.FromSlash(strings.TrimSuffix(prefix, "/"))))
	}
	var errs []error
	for o, err := range b.s.List(ctx, prefix) {
		if err != nil {
			errs = append(errs, err)
			break
		}
		if err := b.s.Delete(ctx, o.Key); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Job is a job's place in the buffer as Jobs reports it.
type Job struct {
	Slug, ID string
	// Modified is the time of the newest of its files.
	Modified time.Time
}

// Jobs calls fn for each job that has files in the buffer, in key
// order; fn's error ends the walk and is returned. Objects that are not
// {slug}/{id}/{file} are skipped.
func (b *Buffer) Jobs(ctx context.Context, fn func(Job) error) error {
	var cur Job
	flush := func() error {
		if cur.ID == "" {
			return nil
		}
		err := fn(cur)
		cur = Job{}
		return err
	}
	for o, err := range b.s.List(ctx, "") {
		if err != nil {
			return err
		}
		parts := strings.Split(o.Key, "/")
		if len(parts) != 3 {
			continue
		}
		if parts[0] != cur.Slug || parts[1] != cur.ID {
			if err := flush(); err != nil {
				return err
			}
			cur = Job{Slug: parts[0], ID: parts[1]}
		}
		if o.Modified.After(cur.Modified) {
			cur.Modified = o.Modified
		}
	}
	return flush()
}

// RemoveTemps removes what crashed writes left in a provider that writes
// through temporary files, older than before.
func (b *Buffer) RemoveTemps(ctx context.Context, before time.Time) (int, error) {
	if t, ok := b.s.(blob.TempRemover); ok {
		return t.RemoveTemps(ctx, "", before)
	}
	return 0, nil
}
