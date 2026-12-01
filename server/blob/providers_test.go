package blob_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/blob/sftptest"
	"github.com/tim-riep/invocheck/server/config"
)

// sizes stores objects of several sizes (empty, one byte, over the
// buffers of the providers) under nested keys and reads them back.
func sizes(t *testing.T, s blob.Store) {
	ctx := context.Background()
	for i, n := range []int{0, 1, 32<<10 + 7, 1<<20 + 3} {
		body := make([]byte, n)
		rand.Read(body)
		key := "sizes/" + strings.Repeat("d/", i) + "obj.bin"
		size := int64(n)
		if i == 3 {
			size = -1 // unknown size
		}
		if err := s.Put(ctx, key, bytes.NewReader(body), size); err != nil {
			t.Fatalf("Put %d bytes: %v", n, err)
		}
		rc, got, err := s.Get(ctx, key)
		if err != nil {
			t.Fatalf("Get %d bytes: %v", n, err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil || got != int64(n) || !bytes.Equal(b, body) {
			t.Fatalf("Get %d bytes: size %d, read %d, %v", n, got, len(b), err)
		}
	}
	var keys []string
	for o, err := range s.List(ctx, "sizes/") {
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, o.Key)
	}
	if want := "sizes/d/d/d/obj.bin,sizes/d/d/obj.bin,sizes/d/obj.bin,sizes/obj.bin"; strings.Join(keys, ",") != want {
		t.Fatalf("List = %v", keys)
	}
	for _, k := range keys {
		if err := s.Delete(ctx, k); err != nil {
			t.Fatal(err)
		}
	}
	for o := range s.List(ctx, "sizes/") {
		t.Fatalf("left after delete: %s", o.Key)
	}
}

func TestFSSizes(t *testing.T) {
	s, err := blob.NewFS(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	sizes(t, s)
}

func sftpStore(t *testing.T, srv *sftptest.Server, o blob.SFTPOptions) *blob.SFTP {
	t.Helper()
	if o.Addr == "" {
		o.Addr = srv.Addr
	}
	if o.User == "" {
		o.User = srv.User
	}
	if o.HostKey == "" {
		o.HostKey = srv.HostKey
	}
	if o.Root == "" {
		o.Root = filepath.ToSlash(filepath.Join(srv.Dir, "archive"))
	}
	if o.Timeout == 0 {
		o.Timeout = 5 * time.Second
	}
	s, err := blob.NewSFTP(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestSFTPPassword(t *testing.T) {
	srv := sftptest.New(t)
	s := sftpStore(t, srv, blob.SFTPOptions{Password: srv.Password})
	conformance(t, s)
	sizes(t, s)
	// The files are below the root, temporary files are gone.
	b, err := os.ReadFile(filepath.Join(srv.Dir, "archive", "other", "x"))
	if err != nil || string(b) != "22" {
		t.Fatalf("file on the server: %q %v", b, err)
	}
	filepath.WalkDir(srv.Dir, func(p string, d os.DirEntry, err error) error {
		if strings.HasPrefix(d.Name(), ".tmp-") {
			t.Errorf("temporary file left: %s", p)
		}
		return nil
	})
	// Deleting the last object removes its directories up to the root.
	ctx := context.Background()
	s.Delete(ctx, "acme/2026/11/05/j2/report.json")
	if _, err := os.Stat(filepath.Join(srv.Dir, "archive", "acme", "2026", "11", "05")); !os.IsNotExist(err) {
		t.Fatalf("empty directory left: %v", err)
	}
	if _, err := os.Stat(filepath.Join(srv.Dir, "archive")); err != nil {
		t.Fatalf("root removed: %v", err)
	}
}

// As TestFSPutWhileDeleting, over SFTP (AL2).
func TestSFTPPutWhileDeleting(t *testing.T) {
	srv := sftptest.New(t)
	putWhileDeleting(t, sftpStore(t, srv, blob.SFTPOptions{Password: srv.Password}), 200)
}

func TestSFTPKeyAndFingerprint(t *testing.T) {
	srv := sftptest.New(t)
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(srv.HostKey))
	if err != nil {
		t.Fatal(err)
	}
	s := sftpStore(t, srv, blob.SFTPOptions{Key: srv.ClientKey, HostKey: ssh.FingerprintSHA256(pub)})
	ctx := context.Background()
	if err := s.Put(ctx, "a/b", strings.NewReader("x"), 1); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Get(ctx, "a/b"); err != nil {
		t.Fatal(err)
	}
}

func TestSFTPWrongHostKey(t *testing.T) {
	srv := sftptest.New(t)
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	otherPub, _ := ssh.NewPublicKey(other)
	ctx := context.Background()
	for name, pin := range map[string]string{
		"key":         strings.TrimSpace(string(ssh.MarshalAuthorizedKey(otherPub))),
		"fingerprint": ssh.FingerprintSHA256(otherPub),
	} {
		s := sftpStore(t, srv, blob.SFTPOptions{Password: srv.Password, HostKey: pin})
		err := s.Put(ctx, "a/b", strings.NewReader("x"), 1)
		if !errors.Is(err, blob.ErrHostKey) {
			t.Errorf("%s: Put with a wrong host key: %v", name, err)
		}
		if _, _, err := s.Get(ctx, "a/b"); !errors.Is(err, blob.ErrHostKey) {
			t.Errorf("%s: Get with a wrong host key: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(srv.Dir, "archive")); !os.IsNotExist(err) {
		t.Fatalf("something was written: %v", err)
	}
	if _, err := blob.NewSFTP(blob.SFTPOptions{Addr: srv.Addr, User: "u", Password: "p"}); err == nil {
		t.Fatal("no host key accepted")
	}
}

func TestSFTPWrongPassword(t *testing.T) {
	srv := sftptest.New(t)
	s := sftpStore(t, srv, blob.SFTPOptions{Password: "wrong"})
	err := s.Put(context.Background(), "a/b", strings.NewReader("x"), 1)
	if err == nil || strings.Contains(err.Error(), "wrong") {
		t.Fatalf("Put with a wrong password: %v", err)
	}
}

func TestSFTPReconnects(t *testing.T) {
	srv := sftptest.New(t)
	s := sftpStore(t, srv, blob.SFTPOptions{Password: srv.Password})
	ctx := context.Background()
	if err := s.Put(ctx, "a/b", strings.NewReader("x"), 1); err != nil {
		t.Fatal(err)
	}
	s.DropConnection()
	if _, _, err := s.Get(ctx, "a/b"); err != nil {
		t.Fatalf("Get after a broken connection: %v", err)
	}
}

// TestSFTPServerHangs: a server that stops answering on an open
// connection fails every operation after the timeout instead of holding
// the caller (the retention sweep, a download) for good, and the
// provider works again once the server does.
func TestSFTPServerHangs(t *testing.T) {
	srv := sftptest.New(t)
	const timeout = 300 * time.Millisecond
	s := sftpStore(t, srv, blob.SFTPOptions{Password: srv.Password, Timeout: timeout})
	ctx := context.Background()
	body := bytes.Repeat([]byte("x"), 200<<10)
	if err := s.Put(ctx, "a/b", bytes.NewReader(body), int64(len(body))); err != nil {
		t.Fatal(err)
	}
	bounded := func(name string, f func() error) {
		t.Helper()
		done := make(chan error, 1)
		start := time.Now()
		go func() { done <- f() }()
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("%s on a hanging server: no error", name)
			}
			if d := time.Since(start); d < timeout {
				t.Errorf("%s failed after %v, before the timeout: %v", name, d, err)
			}
		case <-time.After(20 * timeout):
			t.Fatalf("%s on a hanging server did not return", name)
		}
	}
	// Each operation on an open connection to a server that then hangs.
	// The connection is new after a timeout: its handshake has the short
	// timeout too, which a loaded machine (go test -race ./...) can miss,
	// so a few tries.
	open := func() io.ReadCloser {
		t.Helper()
		srv.Thaw()
		var err error
		for range 5 {
			var rc io.ReadCloser
			if rc, _, err = s.Get(ctx, "a/b"); err == nil {
				return rc
			}
		}
		t.Fatal(err)
		return nil
	}
	rc := open()
	srv.Freeze()
	bounded("Read", func() error { _, err := io.ReadAll(rc); return err })
	rc = open()
	srv.Freeze()
	bounded("Close", rc.Close)
	for _, op := range []struct {
		name string
		f    func() error
	}{
		{"Put", func() error { return s.Put(ctx, "a/c", bytes.NewReader(body), int64(len(body))) }},
		{"Get", func() error { _, _, err := s.Get(ctx, "a/b"); return err }},
		{"Delete", func() error { return s.Delete(ctx, "a/gone") }},
		{"List", func() error {
			for _, err := range s.List(ctx, "a/") {
				if err != nil {
					return err
				}
			}
			return nil
		}},
	} {
		if err := open().Close(); err != nil {
			t.Fatal(err)
		}
		srv.Freeze()
		bounded(op.name, op.f)
	}
	// A new connection whose SFTP subsystem does not answer.
	s.DropConnection()
	bounded("Get on a new connection", func() error { _, _, err := s.Get(ctx, "a/b"); return err })
	srv.Thaw()
	rc, _, err := s.Get(ctx, "a/b")
	if err != nil {
		t.Fatalf("Get after the server answers again: %v", err)
	}
	got, err := io.ReadAll(rc)
	rc.Close()
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("read after the server answers again: %d bytes, %v", len(got), err)
	}
}

// TestS3 runs against a real S3 server (MinIO of deploy/docker-compose.yml)
// when INVOCHECK_TEST_S3_ENDPOINT is set, with INVOCHECK_TEST_S3_BUCKET
// (default invocheck), INVOCHECK_TEST_S3_ACCESS_KEY,
// INVOCHECK_TEST_S3_SECRET_KEY and INVOCHECK_TEST_S3_SECURE (default
// false).
func TestS3(t *testing.T) {
	endpoint := os.Getenv("INVOCHECK_TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("INVOCHECK_TEST_S3_ENDPOINT is not set")
	}
	bucket := os.Getenv("INVOCHECK_TEST_S3_BUCKET")
	if bucket == "" {
		bucket = "invocheck"
	}
	s, err := blob.NewS3(blob.S3Options{Endpoint: endpoint, Bucket: bucket, PathStyle: true,
		AccessKey: os.Getenv("INVOCHECK_TEST_S3_ACCESS_KEY"), SecretKey: os.Getenv("INVOCHECK_TEST_S3_SECRET_KEY"),
		Secure: os.Getenv("INVOCHECK_TEST_S3_SECURE") == "true",
		Prefix: "test-" + time.Now().UTC().Format("20060102T150405.000000000")})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	conformance(t, s)
	sizes(t, s)
	ctx := context.Background()
	for o, err := range s.List(ctx, "") {
		if err == nil {
			s.Delete(ctx, o.Key)
		}
	}
}

func TestOpenProviders(t *testing.T) {
	srv := sftptest.New(t)
	dir := t.TempDir()
	pw := filepath.Join(dir, "pw")
	os.WriteFile(pw, []byte(srv.Password+"\n"), 0o600)
	keyFile := filepath.Join(dir, "key")
	os.WriteFile(keyFile, srv.ClientKey, 0o600)
	f := false
	c := config.Blob{Default: "default", Providers: map[string]config.BlobProvider{
		"default": {Type: "fs"},
		"sftp":    {Type: "sftp", Host: srv.Addr, User: srv.User, PasswordFile: pw, HostKey: srv.HostKey, Root: srv.Dir},
		"sftpkey": {Type: "sftp", Host: srv.Addr, User: srv.User, KeyFile: keyFile, HostKey: srv.HostKey, Root: srv.Dir},
		"minio":   {Type: "s3", Endpoint: "127.0.0.1:1", Bucket: "b", AccessKey: "a", SecretKey: "s", PathStyle: true, Secure: &f},
	}}
	r, err := blob.Open(c, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, name := range []string{"sftp", "sftpkey"} {
		s, _, err := r.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Put(context.Background(), name+"/x", strings.NewReader("1"), 1); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, ok := mustGet(t, r, "minio").(*blob.S3); !ok {
		t.Fatal("minio is no S3 provider")
	}
	// One server, login and directory under two names is one provider
	// (AK1).
	if mustGet(t, r, "sftp") != mustGet(t, r, "sftpkey") {
		t.Error("sftp and sftpkey of one directory are two providers")
	}
	// The key alone logs in: sftpkey above used sftp's password (AL1).
	rk, err := blob.Open(config.Blob{Default: "sftpkey", Providers: map[string]config.BlobProvider{"sftpkey": c.Providers["sftpkey"]}}, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer rk.Close()
	if err := mustGet(t, rk, "sftpkey").Put(context.Background(), "key/x", strings.NewReader("1"), 1); err != nil {
		t.Fatalf("sftpkey alone: %v", err)
	}
	// Another login of the same server and directory is a provider of its
	// own: a server confining each login to its own directory has a "/x"
	// for each (AL1).
	other := c.Providers["sftp"]
	other.User = "other"
	c2 := config.Blob{Default: "sftp", Providers: map[string]config.BlobProvider{"sftp": c.Providers["sftp"], "other": other}}
	r2, err := blob.Open(c2, dir)
	if err != nil {
		t.Fatal(err)
	}
	if mustGet(t, r2, "sftp") == mustGet(t, r2, "other") {
		t.Error("two logins of one server and directory are one provider")
	}
	r2.Close()
	// A second name of a place is checked as the first: its missing key
	// file is refused (AL1).
	badKey := c.Providers["sftpkey"]
	badKey.KeyFile = filepath.Join(dir, "missing")
	c2.Providers["other"] = badKey
	if r2, err := blob.Open(c2, dir); err == nil {
		r2.Close()
		t.Fatal("a missing key file of a second name of a place was accepted")
	}
	c.Providers["bad"] = config.BlobProvider{Type: "sftp", Host: srv.Addr, User: "u", PasswordFile: filepath.Join(dir, "missing"), HostKey: srv.HostKey}
	if _, err := blob.Open(c, dir); err == nil {
		t.Fatal("a missing password file was accepted")
	}
}

func mustGet(t *testing.T, r *blob.Registry, name string) blob.Store {
	s, _, err := r.Get(name)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// strays puts files whose names no key can have into the provider's
// directory root (by hand, as a sync tool or a person might): a listing
// leaves them out, as S3's does, so that every key listed can be
// deleted and a tenant's deletion does not stop at them (AJ3).
func strays(t *testing.T, s blob.Store, root string) {
	t.Helper()
	ctx := context.Background()
	if err := s.Put(ctx, "stray/2026/11/04/j1/report.json", strings.NewReader("{}"), 2); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "stray", "2026", "11", "04", "j1")
	for _, name := range []string{`back\slash`, "ctl\x01", "bad\xff"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "stray", "dir\x02"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "stray", "dir\x02", "f"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for o, err := range s.List(ctx, "stray/") {
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, o.Key)
		if err := s.Delete(ctx, o.Key); err != nil {
			t.Errorf("delete %q: %v", o.Key, err)
		}
	}
	if len(keys) != 1 || keys[0] != "stray/2026/11/04/j1/report.json" {
		t.Errorf("listed %q", keys)
	}
}

func TestFSStrays(t *testing.T) {
	root := t.TempDir()
	s, err := blob.NewFS(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	strays(t, s, root)
}

func TestSFTPStrays(t *testing.T) {
	srv := sftptest.New(t)
	s := sftpStore(t, srv, blob.SFTPOptions{Password: srv.Password})
	strays(t, s, filepath.Join(srv.Dir, "archive"))
}

// leftTemps puts temporary files next to objects, as a Put cut off by a
// crash or a lost connection leaves them, and removes them with
// RemoveTemps: those below the prefix written before the time, and the
// directories they leave empty; nothing else.
func leftTemps(t *testing.T, s blob.TempRemover, root string) {
	t.Helper()
	ctx := context.Background()
	bs := s.(blob.Store)
	for _, k := range []string{"acme/2026/11/04/j1/report.json", "acme/2026/11/05/j3/report.json", "beta/2026/11/04/j1/report.json"} {
		if err := bs.Put(ctx, k, strings.NewReader("{}"), 2); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-time.Hour)
	temp := func(dir, name string, at time.Time) string {
		t.Helper()
		d := filepath.Join(root, filepath.FromSlash(dir))
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(d, name)
		if err := os.WriteFile(p, []byte("<Invoice>part of"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
		return p
	}
	alone := temp("acme/2026/11/04/j2", ".tmp-1-1", old)         // a job never archived
	beside := temp("acme/2026/11/04/j1", ".tmp-1-2", old)        // next to an archived file
	recent := temp("acme/2026/11/05/j3", ".tmp-1-3", time.Now()) // a Put in progress
	other := temp("beta/2026/11/04/j1", ".tmp-1-4", old)         // another tenant's
	hidden := temp("acme/.cache", ".tmp-1-5", old)               // not in a key's directory
	n, err := s.RemoveTemps(ctx, "acme/", time.Now().Add(-time.Minute))
	if err != nil || n != 2 {
		t.Fatalf("removed %d, %v; want 2", n, err)
	}
	for _, p := range []string{alone, beside} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s left: %v", p, err)
		}
	}
	for _, p := range []string{recent, other, hidden} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	// The directory of the job never archived went with its file; the
	// archived one and its file stay.
	if _, err := os.Stat(filepath.Join(root, "acme", "2026", "11", "04", "j2")); !os.IsNotExist(err) {
		t.Errorf("empty directory left: %v", err)
	}
	if _, _, err := bs.Get(ctx, "acme/2026/11/04/j1/report.json"); err != nil {
		t.Errorf("object: %v", err)
	}
	// The zero time removes every one of them, also of one prefix only.
	if n, err := s.RemoveTemps(ctx, "acme/2026/11/05/j3/", time.Time{}); err != nil || n != 1 {
		t.Fatalf("removed %d, %v; want 1", n, err)
	}
	if _, err := os.Stat(recent); !os.IsNotExist(err) {
		t.Errorf("%s left: %v", recent, err)
	}
	if n, err := s.RemoveTemps(ctx, "nobody/", time.Time{}); err != nil || n != 0 {
		t.Fatalf("removed %d, %v below a prefix without objects", n, err)
	}
}

func TestFSRemoveTemps(t *testing.T) {
	root := t.TempDir()
	s, err := blob.NewFS(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	leftTemps(t, s, root)
}

func TestSFTPRemoveTemps(t *testing.T) {
	srv := sftptest.New(t)
	s := sftpStore(t, srv, blob.SFTPOptions{Password: srv.Password})
	leftTemps(t, s, filepath.Join(srv.Dir, "archive"))
}

// staleTemps puts an object into a directory that holds the temporary
// files a crashed process with this process id left, under the next
// sequence numbers: a restarted server, the first process of its
// container again, counts from 1 as the crashed one did. The Put does
// not trip over them (AP2).
func staleTemps(t *testing.T, s blob.Store, root string) {
	t.Helper()
	d := filepath.Join(root, "acme", "2026", "11", "04", "j1")
	if err := os.MkdirAll(d, 0o700); err != nil {
		t.Fatal(err)
	}
	next := blob.NextTempSeq()
	for i := range uint64(8) {
		name := fmt.Sprintf(".tmp-%d-%d", os.Getpid(), next+i)
		if err := os.WriteFile(filepath.Join(d, name), []byte("<Invoice>part of"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Put(context.Background(), "acme/2026/11/04/j1/invoice.xml", strings.NewReader("<Invoice/>"), 10); err != nil {
		t.Fatalf("put next to stale temporary files: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(d, "invoice.xml")); err != nil || string(b) != "<Invoice/>" {
		t.Fatalf("object: %q, %v", b, err)
	}
}

func TestFSPutBesideStaleTemps(t *testing.T) {
	dir := t.TempDir()
	s, err := blob.NewFS(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	staleTemps(t, s, dir)
}

func TestSFTPPutBesideStaleTemps(t *testing.T) {
	srv := sftptest.New(t)
	staleTemps(t, sftpStore(t, srv, blob.SFTPOptions{Password: srv.Password}), filepath.Join(srv.Dir, "archive"))
}

func TestOpenBuffer(t *testing.T) {
	dir := t.TempDir()
	arch := config.Blob{Default: "default", Providers: map[string]config.BlobProvider{
		"default": {Type: "fs"},
		"shared":  {Type: "fs", Root: filepath.Join(dir, "shared")},
		"s3":      {Type: "s3", Endpoint: "s3.example.com", Bucket: "b", Prefix: "archive/", AccessKey: "a", SecretKey: "s"},
	}}
	// The default: data_dir/buffer, without a sync of each file.
	s, err := blob.OpenBuffer(config.BlobProvider{}, arch, dir)
	if err != nil {
		t.Fatal(err)
	}
	if f, ok := s.(*blob.FS); !ok || !f.NoSync || f.Dir() != filepath.Join(dir, "buffer") {
		t.Errorf("default buffer: %#v", s)
	}
	s.Close()
	s, err = blob.OpenBuffer(config.BlobProvider{Type: "s3", Endpoint: "s3.example.com:443", Bucket: "b", Prefix: "buffer/", AccessKey: "a", SecretKey: "s"}, arch, dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.(*blob.S3); !ok {
		t.Errorf("s3 buffer: %T", s)
	}
	s.Close()
	// A place of an archive provider, inside one or around one is
	// refused.
	for _, p := range []config.BlobProvider{
		{Type: "fs", Root: filepath.Join(dir, "archive")},
		{Type: "fs", Root: filepath.Join(dir, "shared", "buffer")},
		{Type: "fs", Root: dir},
		{Type: "s3", Endpoint: "S3.example.com", Bucket: "b", Prefix: "archive/buffer", AccessKey: "a", SecretKey: "s"},
		{Type: "s3", Endpoint: "s3.example.com", Bucket: "b", AccessKey: "a", SecretKey: "s"},
	} {
		if s, err := blob.OpenBuffer(p, arch, dir); err == nil {
			s.Close()
			t.Errorf("%+v: no error", p)
		}
	}
}
