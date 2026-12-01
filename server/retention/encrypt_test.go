package retention_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/retention"
	"github.com/tim-riep/invocheck/server/seal"
)

// withKeys returns a manager over e's database and provider that seals
// with a master key.
func (e *env) withKeys() *retention.Manager {
	e.t.Helper()
	k := make([]byte, seal.KeyLen)
	rand.Read(k)
	m, err := seal.NewMaster(map[string][]byte{"k1": k}, "k1")
	if err != nil {
		e.t.Fatal(err)
	}
	reg, _ := blob.NewRegistry(map[string]blob.Store{"default": e.fs}, "default")
	return retention.New(retention.Options{DB: e.db, Blobs: reg, BufferDir: e.buffer, Keys: seal.NewKeys(e.db, m)})
}

func (e *env) read(m *retention.Manager, tenantID, archiveID int64, file string) (string, int64, error) {
	rc, n, _, err := m.Open(context.Background(), tenantID, archiveID, file)
	if err != nil {
		return "", 0, err
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	return string(b), n, err
}

func (e *env) raw(key string) []byte {
	b, err := os.ReadFile(filepath.Join(e.fsDir(), filepath.FromSlash(key)))
	if err != nil {
		e.t.Fatal(err)
	}
	return b
}

func (e *env) fsDir() string {
	// The provider's root: the archive directory next to the buffer.
	return filepath.Join(filepath.Dir(e.buffer), "archive")
}

func TestEncryptedArchive(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	m := e.withKeys()
	acme := e.tenant("acme", 10)
	j := e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", false)
	if err := m.Archive(ctx, j); err != nil {
		t.Fatal(err)
	}
	as, _ := e.db.Archives(ctx, acme.ID, 10, 0)
	if len(as) != 1 || !as[0].Encrypted {
		t.Fatalf("archive %+v", as)
	}
	a := as[0]
	stored := seal.SealedSize(int64(len("<Invoice/>"))) + seal.SealedSize(int64(len(`{"valid":true}`)))
	if a.Size != stored || e.usage("acme").Bytes != stored {
		t.Fatalf("size %d, usage %d, want the stored %d", a.Size, e.usage("acme").Bytes, stored)
	}
	raw := e.raw(a.KeyPrefix + "invoice.xml")
	if !seal.IsSealed(raw) || bytes.Contains(raw, []byte("Invoice")) {
		t.Fatalf("stored in the clear: %q", raw)
	}
	if s, n, err := e.read(m, acme.ID, a.ID, "invoice.xml"); err != nil || s != "<Invoice/>" || n != int64(len(s)) {
		t.Fatalf("open: %q %d %v", s, n, err)
	}
	// The recount counts what is stored, as the archive does.
	if _, err := m.Recount(ctx); err != nil || e.usage("acme").Bytes != stored {
		t.Fatalf("recount: %v, usage %+v", err, e.usage("acme"))
	}
	// The export holds the plaintext.
	var zb bytes.Buffer
	if err := m.Export(ctx, acme, &zb); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(zb.Bytes()), int64(zb.Len()))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range zr.File {
		if f.Name == "archive/"+j.ID+"/invoice.xml" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			found = string(b) == "<Invoice/>"
		}
	}
	if !found {
		t.Fatal("the export lacks the decrypted invoice")
	}
	for _, f := range zr.File {
		if f.Name == "archives.json" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			if !bytes.Contains(b, []byte(`"encrypted": true`)) {
				t.Fatalf("archives.json: %s", b)
			}
		}
	}
	// Without the keys, the sealed object does not open.
	if _, _, err := e.read(e.m, acme.ID, a.ID, "invoice.xml"); !errors.Is(err, seal.ErrNoKeys) {
		t.Fatalf("without keys: %v", err)
	}
	// Tampered with: a flipped byte, a plain object in its place.
	path := filepath.Join(e.fsDir(), filepath.FromSlash(a.KeyPrefix+"invoice.xml"))
	bad := bytes.Clone(raw)
	bad[len(bad)-1] ^= 1
	os.WriteFile(path, bad, 0o600)
	if _, _, err := e.read(m, acme.ID, a.ID, "invoice.xml"); !errors.Is(err, seal.ErrTampered) {
		t.Fatalf("flipped byte: %v", err)
	}
	os.WriteFile(path, []byte("<Forged/>"), 0o600)
	if _, _, err := e.read(m, acme.ID, a.ID, "invoice.xml"); !errors.Is(err, retention.ErrPlainObject) {
		t.Fatalf("plain object in an encrypted archive: %v", err)
	}
	if err := m.Export(ctx, acme, io.Discard); !errors.Is(err, seal.ErrTampered) {
		t.Fatalf("export of a tampered archive: %v", err)
	}
	// Deleting the tenant deletes the sealed objects and its data keys.
	os.WriteFile(path, raw, 0o600)
	if err := m.DeleteTenant(ctx, acme); err != nil {
		t.Fatal(err)
	}
	if ks := e.keys(""); len(ks) != 0 {
		t.Fatalf("left %v", ks)
	}
	if ks, _ := e.db.DataKeys(ctx); len(ks) != 0 {
		t.Fatalf("data keys left: %d", len(ks))
	}
}

func TestEncryptExistingArchives(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 10)
	// Archived before encryption was turned on.
	for _, id := range []string{"aaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbb"} {
		if err := e.m.Archive(ctx, e.job(acme, id, true)); err != nil {
			t.Fatal(err)
		}
	}
	// The temporary file of an encryption cut off by a crash goes at
	// the start.
	stale := filepath.Join(filepath.Dir(e.buffer), "encrypt-1.tmp")
	os.WriteFile(stale, []byte("<Invoice/>"), 0o600)
	e.m.Start(cancelled())
	e.m.Wait()
	if _, err := os.Stat(stale); err == nil {
		t.Fatal("the stale temporary file of an encryption is left")
	}
	if _, err := e.m.Encrypt(ctx); !errors.Is(err, retention.ErrEncryptionOff) {
		t.Fatalf("encrypt without keys: %v", err)
	}
	m := e.withKeys()
	as, _ := e.db.Archives(ctx, acme.ID, 10, 0)
	// Both are read: plain archives, and a new sealed one.
	if s, _, err := e.read(m, acme.ID, as[0].ID, "report.html"); err != nil || s != "<html></html>" {
		t.Fatalf("plain archive with keys: %q %v", s, err)
	}
	if n, _, _ := e.db.EncryptionStatus(ctx, acme.ID); n != 2 {
		t.Fatalf("archives %d", n)
	}
	res, err := m.Encrypt(ctx)
	if err != nil || res.Archives != 2 || res.Objects != 6 {
		t.Fatalf("encrypt: %+v %v", res, err)
	}
	if n, enc, _ := e.db.EncryptionStatus(ctx, acme.ID); n != 2 || enc != 2 {
		t.Fatalf("status %d of %d", enc, n)
	}
	as, _ = e.db.Archives(ctx, acme.ID, 10, 0)
	var total int64
	for _, a := range as {
		for _, f := range a.Files {
			if !seal.IsSealed(e.raw(a.KeyPrefix + f)) {
				t.Fatalf("%s%s not sealed", a.KeyPrefix, f)
			}
		}
		if s, n, err := e.read(m, acme.ID, a.ID, "invoice.xml"); err != nil || s != "<Invoice/>" || n != 10 {
			t.Fatalf("after encrypt: %q %d %v", s, n, err)
		}
		total += a.Size
	}
	if u := e.usage("acme"); u.Bytes != total {
		t.Fatalf("usage %d, archives %d", u.Bytes, total)
	}
	if _, err := m.Recount(ctx); err != nil || e.usage("acme").Bytes != total {
		t.Fatalf("recount %v: %d, want %d", err, e.usage("acme").Bytes, total)
	}
	// Once more: nothing to do.
	if res, err := m.Encrypt(ctx); err != nil || res != (retention.EncryptResult{}) {
		t.Fatalf("again: %+v %v", res, err)
	}
}

func TestReconcileAdoptsEncryptedArchive(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	m := e.withKeys()
	acme := e.tenant("acme", 10)
	if err := m.Archive(ctx, e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", false)); err != nil {
		t.Fatal(err)
	}
	as, _ := e.db.Archives(ctx, acme.ID, 10, 0)
	if err := e.db.DeleteArchive(ctx, acme.ID, as[0].ID); err != nil {
		t.Fatal(err)
	}
	if res, err := m.ReconcileAfter(ctx, 0); err != nil || res.Adopted != 1 {
		t.Fatalf("reconcile: %+v %v", res, err)
	}
	as, _ = e.db.Archives(ctx, acme.ID, 10, 0)
	if len(as) != 1 || !as[0].Encrypted || as[0].Size != seal.SealedSize(10)+seal.SealedSize(14) {
		t.Fatalf("adopted %+v", as)
	}
	if s, _, err := e.read(m, acme.ID, as[0].ID, "report.json"); err != nil || s != `{"valid":true}` {
		t.Fatalf("adopted: %q %v", s, err)
	}
}

func cancelled() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}
