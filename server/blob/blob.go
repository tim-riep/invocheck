// Package blob stores the archive of the server (retention) in a
// pluggable storage provider. A Store holds objects under keys like
// "acme/2026/11/04/{job id}/report.json": slash-separated, relative,
// without empty, "." or ".." segments and without segments that start
// with a dot (the providers keep their temporary files there).
//
// Providers are named in the configuration (blob.providers); a Registry
// opens them and answers a tenant's provider name, "" being the default.
package blob

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"iter"
	"os"
	"path"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"
)

// Object is a stored object as List reports it.
type Object struct {
	Key      string
	Size     int64
	Modified time.Time
}

// Store is a storage provider.
type Store interface {
	// Put stores r under key, replacing an object there. size is the
	// length of r, or -1 if unknown; a reader that ends early or late
	// fails the Put and leaves no object.
	Put(ctx context.Context, key string, r io.Reader, size int64) error
	// Get opens the object at key with its size. ErrNotFound if there is
	// none.
	Get(ctx context.Context, key string) (io.ReadCloser, int64, error)
	// Delete removes the object at key; a missing object is no error.
	Delete(ctx context.Context, key string) error
	// List yields the objects whose key starts with prefix, in key
	// order. A failure is yielded as the last element.
	List(ctx context.Context, prefix string) iter.Seq2[Object, error]
	Close() error
}

// TempPrefix starts the names of the temporary files the fs and sftp
// providers write an object to before they rename it in place.
const TempPrefix = ".tmp-"

// TempRemover is a Store whose Put writes through a temporary file next
// to the object (TempPrefix). A crash, or a connection lost before the
// failed Put removed it again, leaves the file behind with part of the
// object in it, where List does not show it: nothing deleted it, not the
// archive at its date nor the deletion of its tenant.
type TempRemover interface {
	// RemoveTemps removes the temporary files below prefix written
	// before before (the zero time: all), and the directories they leave
	// empty, as Delete does. It returns how many files it removed.
	RemoveTemps(ctx context.Context, prefix string, before time.Time) (int, error)
}

// tempName is the name of a new temporary file of a Put: the process id
// and a sequence number, which a crash restarts with the same process id
// (the first process of a container), and a random part, so the
// temporary file a crashed process left behind, or one of another
// gateway writing to the same SFTP server, does not hold the name: the
// file is created exclusively, and a Put that found the name taken
// failed until the sequence number went past it.
func tempName(dir string) string {
	var r [6]byte
	rand.Read(r[:])
	return path.Join(dir, fmt.Sprintf("%s%d-%d-%s", TempPrefix, os.Getpid(), tmpSeq.Add(1), hex.EncodeToString(r[:])))
}

var tmpSeq atomic.Uint64

// tempOf reports whether a file named name, written at mod, is a
// temporary file RemoveTemps removes with before.
func tempOf(name string, mod, before time.Time) bool {
	return strings.HasPrefix(name, TempPrefix) && (before.IsZero() || mod.Before(before))
}

var (
	// ErrNotFound: no object at the key.
	ErrNotFound = errors.New("blob: not found")
	// ErrBadKey: the key is not a clean relative key.
	ErrBadKey = errors.New("blob: bad key")
)

// MaxKey is the longest key.
const MaxKey = 1024

// CleanKey returns key if it is a clean key, else ErrBadKey. It does not
// repair a key: a key that would mean something else after cleaning (like
// "a/../b") is refused, so no key can escape a provider's root.
func CleanKey(key string) (string, error) {
	if err := checkPath(key); err != nil {
		return "", fmt.Errorf("%w %q: %s", ErrBadKey, key, err)
	}
	return key, nil
}

// CleanPrefix checks a List prefix: "" (everything), or a clean key with
// an optional trailing slash.
func CleanPrefix(prefix string) (string, error) {
	if prefix == "" {
		return "", nil
	}
	if err := checkPath(strings.TrimSuffix(prefix, "/")); err != nil {
		return "", fmt.Errorf("%w: prefix %q: %s", ErrBadKey, prefix, err)
	}
	return prefix, nil
}

func checkPath(key string) error {
	switch {
	case key == "":
		return errors.New("empty")
	case len(key) > MaxKey:
		return errors.New("too long")
	case !utf8.ValidString(key):
		return errors.New("not UTF-8")
	case strings.ContainsRune(key, '\\'):
		return errors.New("backslash")
	}
	for _, r := range key {
		if unicode.IsControl(r) {
			return errors.New("control character")
		}
	}
	for seg := range strings.SplitSeq(key, "/") {
		switch {
		case seg == "":
			return errors.New("empty segment (leading, trailing or double slash)")
		case seg[0] == '.':
			return errors.New("segment starts with a dot")
		case strings.ContainsRune(seg, ':'):
			return errors.New("colon")
		}
	}
	return nil
}

// Registry holds the configured providers by name.
type Registry struct {
	stores   map[string]Store
	def      string
	overlaps []string
	// shadows maps the first name below an outer place to the inner
	// providers there (AM2).
	shadows map[string][]string
}

// Overlaps names the providers whose places overlap, one inside the
// other (Open); the server warns of them at its start.
func (r *Registry) Overlaps() []string { return r.overlaps }

// Shadowed describes the providers whose place lies below slug/ in
// another provider, so that the objects below that slug include every
// object of theirs; a tenant of the slug must not be deleted (AM2).
func (r *Registry) Shadowed(slug string) []string { return r.shadows[slug] }

// NewRegistry returns a registry of the stores; def names the default.
func NewRegistry(stores map[string]Store, def string) (*Registry, error) {
	if _, ok := stores[def]; !ok {
		return nil, fmt.Errorf("blob: the default provider %q is not configured", def)
	}
	return &Registry{stores: stores, def: def}, nil
}

// Default is the name of the default provider.
func (r *Registry) Default() string { return r.def }

// Resolve returns the name a tenant's setting stands for: "" is the
// default.
func (r *Registry) Resolve(name string) string {
	if name == "" {
		return r.def
	}
	return name
}

// Get returns the provider of the name ("" the default) and its resolved
// name; an error if it is not configured.
func (r *Registry) Get(name string) (Store, string, error) {
	name = r.Resolve(name)
	s, ok := r.stores[name]
	if !ok {
		return nil, name, fmt.Errorf("blob: provider %q is not configured", name)
	}
	return s, name, nil
}

// Kind is the type of the named provider (fs, sftp, s3), "" if it is not
// configured.
func (r *Registry) Kind(name string) string {
	switch r.stores[r.Resolve(name)].(type) {
	case *FS:
		return "fs"
	case *SFTP:
		return "sftp"
	case *S3:
		return "s3"
	}
	return ""
}

// Names are the configured providers' names, sorted.
func (r *Registry) Names() []string {
	ns := make([]string, 0, len(r.stores))
	for n := range r.stores {
		ns = append(ns, n)
	}
	sort.Strings(ns)
	return ns
}

// Close closes every provider, once also when it has several names.
func (r *Registry) Close() error {
	var errs []error
	closed := map[Store]bool{}
	for _, s := range r.stores {
		if !closed[s] {
			closed[s] = true
			errs = append(errs, s.Close())
		}
	}
	return errors.Join(errs...)
}

// sortEntries sorts the entries of one directory so that a walk that goes
// into each directory where it stands yields the keys in key order: a
// directory's keys all start with its name and a slash, so it is placed
// by that (a file "a-b" comes before the keys of a directory "a", as '-'
// sorts before '/').
func sortEntries[E any](entries []E, nameDir func(E) (string, bool)) {
	sortKey := func(e E) string {
		n, dir := nameDir(e)
		if dir {
			return n + "/"
		}
		return n
	}
	slices.SortFunc(entries, func(a, b E) int { return strings.Compare(sortKey(a), sortKey(b)) })
}
