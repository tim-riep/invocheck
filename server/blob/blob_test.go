package blob_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/config"
)

func TestCleanKey(t *testing.T) {
	good := []string{"a", "acme/2026/11/04/abc/report.json", "a b/c-d_e.f"}
	for _, k := range good {
		if _, err := blob.CleanKey(k); err != nil {
			t.Errorf("CleanKey(%q): %v", k, err)
		}
	}
	bad := []string{"", "/etc/passwd", "../x", "a/../../x", "a/..", "a/./b", "a//b", "a/", ".hidden", "a/.tmp-1",
		`a\..\b`, "c:/x", "a\x00b", "a\nb", strings.Repeat("a", blob.MaxKey+1), "\xff"}
	for _, k := range bad {
		if _, err := blob.CleanKey(k); !errors.Is(err, blob.ErrBadKey) {
			t.Errorf("CleanKey(%q) = %v, want ErrBadKey", k, err)
		}
	}
}

// conformance runs the behaviour every provider must have.
func conformance(t *testing.T, s blob.Store) {
	ctx := context.Background()
	put := func(key, body string) {
		t.Helper()
		if err := s.Put(ctx, key, strings.NewReader(body), int64(len(body))); err != nil {
			t.Fatalf("Put %s: %v", key, err)
		}
	}
	put("acme/2026/11/04/j1/invoice.xml", "<x/>")
	put("acme/2026/11/04/j1/report.json", "{}")
	put("acme/2026/11/05/j2/report.json", "{\"a\":1}")
	put("acmex/2026/11/04/j3/report.json", "[]")
	put("other/x", "1")
	// Replace.
	put("other/x", "22")

	rc, n, err := s.Get(ctx, "other/x")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	rc.Close()
	if string(b) != "22" || n != 2 {
		t.Fatalf("Get = %q, %d", b, n)
	}
	if _, _, err := s.Get(ctx, "nope/x"); !errors.Is(err, blob.ErrNotFound) {
		t.Fatalf("Get missing: %v", err)
	}
	list := func(prefix string) []string {
		t.Helper()
		var keys []string
		for o, err := range s.List(ctx, prefix) {
			if err != nil {
				t.Fatalf("List %q: %v", prefix, err)
			}
			keys = append(keys, o.Key)
		}
		return keys
	}
	if got := strings.Join(list("acme/"), ","); got != "acme/2026/11/04/j1/invoice.xml,acme/2026/11/04/j1/report.json,acme/2026/11/05/j2/report.json" {
		t.Fatalf("List acme/ = %s", got)
	}
	if got := strings.Join(list("acme/2026/11/0"), ","); got != "acme/2026/11/04/j1/invoice.xml,acme/2026/11/04/j1/report.json,acme/2026/11/05/j2/report.json" {
		t.Fatalf("List partial = %s", got)
	}
	if got := len(list("")); got != 5 {
		t.Fatalf("List all = %d objects", got)
	}
	if got := list("missing/"); len(got) != 0 {
		t.Fatalf("List missing = %v", got)
	}
	// Below an object as if it were a directory: nothing, as with S3,
	// not an error that would stop a tenant's deletion or recount.
	if got := list("other/x/"); len(got) != 0 {
		t.Fatalf("List below an object = %v", got)
	}
	if got := list("other/x/y"); len(got) != 0 {
		t.Fatalf("List below an object = %v", got)
	}
	var size int64
	for o, err := range s.List(ctx, "acme/2026/11/04/j1/") {
		if err != nil {
			t.Fatal(err)
		}
		size += o.Size
	}
	if size != 6 {
		t.Fatalf("size = %d", size)
	}
	if err := s.Delete(ctx, "acme/2026/11/04/j1/invoice.xml"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, "acme/2026/11/04/j1/invoice.xml"); err != nil {
		t.Fatalf("second delete: %v", err)
	}
	if got := len(list("acme/")); got != 2 {
		t.Fatalf("after delete: %d", got)
	}
	// A short reader fails and leaves nothing.
	if err := s.Put(ctx, "short/x", strings.NewReader("ab"), 5); err == nil {
		t.Fatal("short Put succeeded")
	}
	if _, _, err := s.Get(ctx, "short/x"); !errors.Is(err, blob.ErrNotFound) {
		t.Fatalf("short Put left an object: %v", err)
	}
	// Bad keys are refused by every method.
	for _, k := range []string{"../escape", "/abs", "a/../../b"} {
		if err := s.Put(ctx, k, bytes.NewReader(nil), 0); !errors.Is(err, blob.ErrBadKey) {
			t.Errorf("Put %q: %v", k, err)
		}
		if _, _, err := s.Get(ctx, k); !errors.Is(err, blob.ErrBadKey) {
			t.Errorf("Get %q: %v", k, err)
		}
		if err := s.Delete(ctx, k); !errors.Is(err, blob.ErrBadKey) {
			t.Errorf("Delete %q: %v", k, err)
		}
	}
	for _, err := range s.List(ctx, "../") {
		if !errors.Is(err, blob.ErrBadKey) {
			t.Errorf("List ../: %v", err)
		}
	}
	// Key order across directories and files whose names sort around
	// '/' ('-' and '.' before it, '0' after it), as S3 lists.
	order := []string{"ord/a-b", "ord/a.c", "ord/a/x", "ord/a/y/z", "ord/a0", "ord/b/c"}
	for _, k := range []string{"ord/a0", "ord/b/c", "ord/a/y/z", "ord/a.c", "ord/a/x", "ord/a-b"} {
		put(k, "1")
	}
	if got := strings.Join(list("ord/"), ","); got != strings.Join(order, ",") {
		t.Fatalf("List order = %s", got)
	}
	// Each object deleted as it is listed, directories emptied on the
	// way (a tenant's deletion, AI2): every object is listed once.
	var seen []string
	for o, err := range s.List(ctx, "ord/") {
		if err != nil {
			t.Fatalf("List while deleting: %v", err)
		}
		seen = append(seen, o.Key)
		if err := s.Delete(ctx, o.Key); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Join(seen, ",") != strings.Join(order, ",") {
		t.Fatalf("List while deleting = %v", seen)
	}
	if got := list("ord/"); len(got) != 0 {
		t.Fatalf("left after deleting: %v", got)
	}
	// Stopping early stops.
	put("stop/a", "1")
	put("stop/b", "1")
	for range s.List(ctx, "stop/") {
		break
	}
}

func TestFS(t *testing.T) {
	dir := t.TempDir()
	s, err := blob.NewFS(filepath.Join(dir, "root"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	conformance(t, s)
	// Nothing was written outside the root.
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("entries next to the root: %v", entries)
	}
	// The directories of deleted objects go.
	ctx := context.Background()
	s.Delete(ctx, "acme/2026/11/05/j2/report.json")
	if _, err := os.Stat(filepath.Join(dir, "root", "acme", "2026", "11", "05")); !os.IsNotExist(err) {
		t.Fatalf("empty directory left: %v", err)
	}
}

func TestFSSymlinkOutside(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(dir, "outside")
	os.MkdirAll(outside, 0o700)
	os.WriteFile(filepath.Join(outside, "secret"), []byte("s"), 0o600)
	s, err := blob.NewFS(filepath.Join(dir, "root"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := os.Symlink(outside, filepath.Join(dir, "root", "link")); err != nil {
		t.Skip(err)
	}
	ctx := context.Background()
	if _, _, err := s.Get(ctx, "link/secret"); err == nil {
		t.Fatal("Get through a symlink out of the root succeeded")
	}
	if err := s.Put(ctx, "link/new", strings.NewReader("x"), 1); err == nil {
		t.Fatal("Put through a symlink out of the root succeeded")
	}
	if _, err := os.Stat(filepath.Join(outside, "new")); !os.IsNotExist(err) {
		t.Fatal("a file was written outside the root")
	}
	for o := range s.List(ctx, "") {
		if strings.HasPrefix(o.Key, "link") {
			t.Fatalf("List followed the link: %s", o.Key)
		}
	}
}

func TestRegistry(t *testing.T) {
	s, _ := blob.NewFS(t.TempDir())
	if _, err := blob.NewRegistry(map[string]blob.Store{"a": s}, "b"); err == nil {
		t.Fatal("missing default accepted")
	}
	r, err := blob.NewRegistry(map[string]blob.Store{"a": s}, "a")
	if err != nil {
		t.Fatal(err)
	}
	if _, name, err := r.Get(""); err != nil || name != "a" {
		t.Fatalf("Get default: %s %v", name, err)
	}
	if _, _, err := r.Get("x"); err == nil {
		t.Fatal("unknown provider found")
	}
	r.Close()
}

func TestOpen(t *testing.T) {
	dir := t.TempDir()
	r, err := blob.Open(config.Blob{Default: "default", Providers: map[string]config.BlobProvider{"default": {Type: "fs"}}}, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	s, _, _ := r.Get("")
	if s.(*blob.FS).Dir() != filepath.Join(dir, "archive") {
		t.Fatalf("root %s", s.(*blob.FS).Dir())
	}
}

// Names of one place share one provider (AK1): two fs providers of one
// directory (here one without a root and one naming data_dir/archive
// through a symbolic link), sftp providers of one server and directory,
// s3 providers of one bucket and prefix; others are their own. The
// registry closes a shared provider once.
func TestOpenSharesAPlace(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "archive"), 0o700)
	if err := os.Symlink(filepath.Join(dir, "archive"), filepath.Join(dir, "link")); err != nil {
		t.Skip("no symbolic links:", err)
	}
	f := false
	s3 := func(endpoint, prefix string) config.BlobProvider {
		return config.BlobProvider{Type: "s3", Endpoint: endpoint, Bucket: "b", Prefix: prefix, AccessKey: "a", SecretKey: "s", PathStyle: true, Secure: &f}
	}
	sftp := func(host string) config.BlobProvider {
		return config.BlobProvider{Type: "sftp", Host: host, User: "u", Password: "p", Root: "/a",
			HostKey: "SHA256:" + strings.Repeat("A", 43)}
	}
	r, err := blob.Open(config.Blob{Default: "a", Providers: map[string]config.BlobProvider{
		"a": {Type: "fs"}, "b": {Type: "fs", Root: filepath.Join(dir, "link") + "/"}, "c": {Type: "fs", Root: filepath.Join(dir, "other")},
		"s1": s3("127.0.0.1:1", "x/"), "s2": s3("127.0.0.1:1", "/x"), "s3": s3("127.0.0.1:1", "y"), "s4": s3("127.0.0.2:1", "x"),
		// The port of the scheme spelled out or not (AN2).
		"s5": s3("Minio.test", "x"), "s6": s3("minio.test:80", "x"), "s7": s3("[::1]", "x"), "s8": s3("[::1]:80", "x"),
		"s9": s3("minio.test:443", "x"),
		// An IPv6 address with brackets, without, and with the port.
		"f1": sftp("[::1]"), "f2": sftp("::1"), "f3": sftp("[::1]:22"), "f4": sftp("[::1]:2222"),
	}}, dir)
	if err != nil {
		t.Fatal(err)
	}
	get := func(name string) blob.Store {
		s, _, err := r.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	for _, c := range []struct {
		a, b string
		same bool
	}{{"a", "b", true}, {"a", "c", false}, {"s1", "s2", true}, {"s1", "s3", false}, {"s1", "s4", false},
		{"s5", "s6", true}, {"s7", "s8", true}, {"s5", "s9", false},
		{"f1", "f2", true}, {"f1", "f3", true}, {"f1", "f4", false}} {
		if got := get(c.a) == get(c.b); got != c.same {
			t.Errorf("%s and %s one provider: %v, want %v", c.a, c.b, got, c.same)
		}
	}
	if err := r.Close(); err != nil {
		t.Errorf("close: %v", err)
	}
}

// The fs provider lists as it walks, a directory at a time, not every
// key read first (AI2): an object put in a directory the walk has not
// read yet is listed.
func TestFSListsAsItWalks(t *testing.T) {
	s, err := blob.NewFS(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	for _, k := range []string{"t/2026/11/01/a/invoice.xml", "t/2026/11/03/c/invoice.xml"} {
		if err := s.Put(ctx, k, strings.NewReader("1"), 1); err != nil {
			t.Fatal(err)
		}
	}
	var keys []string
	for o, err := range s.List(ctx, "t/") {
		if err != nil {
			t.Fatal(err)
		}
		if len(keys) == 0 {
			if err := s.Put(ctx, "t/2026/11/03/c/report.json", strings.NewReader("1"), 1); err != nil {
				t.Fatal(err)
			}
		}
		keys = append(keys, o.Key)
	}
	if len(keys) != 3 || keys[2] != "t/2026/11/03/c/report.json" {
		t.Errorf("listed %v", keys)
	}
}

// A Put while the last object of a sibling directory is deleted: the
// Delete removes the parents it emptied, which may be the directory the
// Put has just made and not yet written into (AL2). Archiving a job and
// deleting an expired archive of the same day do this.
func TestFSPutWhileDeleting(t *testing.T) {
	s, err := blob.NewFS(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	putWhileDeleting(t, s, 300)
}

func putWhileDeleting(t *testing.T, s blob.Store, n int) {
	t.Helper()
	ctx := context.Background()
	for i := range n {
		a := fmt.Sprintf("t/%d/a/x", i)
		if err := s.Put(ctx, a, strings.NewReader("1"), 1); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- s.Delete(ctx, a) }()
		if err := s.Put(ctx, fmt.Sprintf("t/%d/b/y", i), strings.NewReader("1"), 1); err != nil {
			t.Fatalf("put while deleting: %v", err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}

// Places one inside the other are named, for a warning at the start: a
// root below another's, a prefix below another's in one bucket. Names of
// one place, places side by side and a prefix that only begins like
// another are not (AL3).
func TestOpenOverlaps(t *testing.T) {
	dir := t.TempDir()
	f := false
	s3 := func(bucket, prefix string) config.BlobProvider {
		return config.BlobProvider{Type: "s3", Endpoint: "127.0.0.1:1", Bucket: bucket, Prefix: prefix, AccessKey: "a", SecretKey: "s", PathStyle: true, Secure: &f}
	}
	r, err := blob.Open(config.Blob{Default: "a", Providers: map[string]config.BlobProvider{
		"a": {Type: "fs"}, "a2": {Type: "fs", Root: filepath.Join(dir, "archive")}, "acme": {Type: "fs", Root: filepath.Join(dir, "archive", "acme")},
		"other": {Type: "fs", Root: filepath.Join(dir, "archive2")},
		"s1":    s3("b", ""), "s2": s3("b", "/in/"), "s3": s3("b", "inner"), "s4": s3("c", "in"),
	}}, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	got := r.Overlaps()
	want := []string{
		`the place of blob provider "acme" is inside the one of "a"`,
		`the place of blob provider "s2" is inside the one of "s1"`,
		`the place of blob provider "s3" is inside the one of "s1"`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("overlaps:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	} // The slugs whose tenants must not be deleted (AM2).
	for slug, want := range map[string]string{
		"acme": `"acme" (below acme/ in "a")`, "in": `"s2" (below in/ in "s1")`, "inner": `"s3" (below inner/ in "s1")`, "other": "", "archive2": "",
	} {
		if got := strings.Join(r.Shadowed(slug), ", "); got != want {
			t.Errorf("Shadowed(%q) = %q, want %q", slug, got, want)
		}
	}
}

// An fs provider whose place holds the data directory, or is it, is
// warned of, and the slugs that would delete the database or the buffer
// are named (AM2).
func TestOpenDataDirInAPlace(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "srv", "invocheck")
	r, err := blob.Open(config.Blob{Default: "up", Providers: map[string]config.BlobProvider{
		"up": {Type: "fs", Root: dir}, "same": {Type: "fs", Root: data}, "apart": {Type: "fs", Root: t.TempDir()},
	}}, data)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	got := strings.Join(r.Overlaps(), "\n")
	for _, want := range []string{
		`the data directory is inside the place of blob provider "up"`,
		`the data directory is the place of blob provider "same"`,
		`the place of blob provider "same" is inside the one of "up"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("overlaps:\n%s\nwant %s", got, want)
		}
	}
	if strings.Contains(got, `"apart"`) {
		t.Errorf("overlaps:\n%s\nwant nothing of apart", got)
	}
	if s := strings.Join(r.Shadowed("srv"), ", "); !strings.Contains(s, `the data directory (below srv/ in "up")`) {
		t.Errorf("Shadowed(srv) = %q", s)
	}
	if s := strings.Join(r.Shadowed("buffer"), ", "); s != `the data directory's buffer (below buffer/ in "same")` {
		t.Errorf("Shadowed(buffer) = %q", s)
	} // A place inside a tenant's buffer goes with that tenant's buffer.
	r2, err := blob.Open(config.Blob{Default: "in", Providers: map[string]config.BlobProvider{
		"in": {Type: "fs", Root: filepath.Join(data, "buffer", "acme", "x")},
	}}, data)
	if err != nil {
		t.Fatal(err)
	}
	defer r2.Close()
	if got := strings.Join(r2.Overlaps(), "\n"); got != `the place of blob provider "in" is inside the data directory's buffer` {
		t.Errorf("overlaps: %s", got)
	}
	if s := strings.Join(r2.Shadowed("acme"), ", "); s != `"in" (below the buffer of acme)` {
		t.Errorf("Shadowed(acme) = %q", s)
	}
}
