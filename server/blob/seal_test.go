package blob_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"path/filepath"
	"testing"

	"github.com/tim-riep/invocheck/server/internal/storetest"
	"github.com/tim-riep/invocheck/server/seal"
)

// Sealed objects through the S3 provider: the sealed size is the size
// the Put announces, also for an object uploaded in parts (over 16 MiB),
// and a tampered object in the bucket does not open.
func TestSealedS3(t *testing.T) {
	ctx := context.Background()
	f, s := newFakeS3(t, "")
	db, err := storetest.Open(t, filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	acme, err := db.CreateTenant(ctx, "acme", "Acme")
	if err != nil {
		t.Fatal(err)
	}
	mk := make([]byte, seal.KeyLen)
	rand.Read(mk)
	m, _ := seal.NewMaster(map[string][]byte{"k": mk}, "k")
	keys := seal.NewKeys(db, m)
	for _, n := range []int{0, 1000, 17 << 20} {
		p := make([]byte, n)
		rand.Read(p)
		key := "acme/2026/12/01/job/invoice.xml"
		stored, err := keys.Put(ctx, s, acme.ID, key, bytes.NewReader(p), int64(n))
		if err != nil {
			t.Fatalf("%d: put: %v", n, err)
		}
		for o, err := range s.List(ctx, "acme/") {
			if err != nil || o.Size != stored {
				t.Fatalf("%d: listed %d, put %d: %v", n, o.Size, stored, err)
			}
		}
		rc, size, sealed, err := seal.Open(ctx, keys, s, acme.ID, key)
		if err != nil || !sealed || size != int64(n) {
			t.Fatalf("%d: open: %d %t %v", n, size, sealed, err)
		}
		got, err := io.ReadAll(rc)
		rc.Close()
		if err != nil || !bytes.Equal(got, p) {
			t.Fatalf("%d: read: %v", n, err)
		}
	}
	f.mu.Lock()
	for k, b := range f.objs {
		b[len(b)/2] ^= 1
		f.objs[k] = b
	}
	f.mu.Unlock()
	rc, _, _, err := seal.Open(ctx, keys, s, acme.ID, "acme/2026/12/01/job/invoice.xml")
	if err == nil {
		_, err = io.Copy(io.Discard, rc)
		rc.Close()
	}
	if !errors.Is(err, seal.ErrTampered) {
		t.Fatalf("a tampered object: %v, want ErrTampered", err)
	}
}
