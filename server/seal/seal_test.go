package seal

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/internal/storetest"
	"github.com/tim-riep/invocheck/server/store"
)

const testID = "0123456789abcdef"

func testKey() []byte {
	k := make([]byte, KeyLen)
	rand.Read(k)
	return k
}

func sealBytes(t *testing.T, p []byte, key []byte, objKey string) []byte {
	t.Helper()
	var b bytes.Buffer
	w, err := NewWriter(&b, testID, key, objKey)
	if err != nil {
		t.Fatal(err)
	}
	// Written in odd pieces, so that chunks are cut across writes.
	for q := p; len(q) > 0; {
		n := min(len(q), 1000)
		if _, err := w.Write(q[:n]); err != nil {
			t.Fatal(err)
		}
		q = q[n:]
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func openBytes(c []byte, key []byte, objKey string) ([]byte, error) {
	r, err := NewReader(bytes.NewReader(c), objKey, func(id string) ([]byte, error) {
		if id != testID {
			return nil, errors.New("unknown id " + id)
		}
		return key, nil
	})
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

func TestRoundTripAndSizes(t *testing.T) {
	key := testKey()
	for _, n := range []int{0, 1, 15, 16, ChunkSize - 1, ChunkSize, ChunkSize + 1, 3 * ChunkSize, 3*ChunkSize + 7} {
		p := make([]byte, n)
		rand.Read(p)
		c := sealBytes(t, p, key, "acme/a")
		if !IsSealed(c) {
			t.Fatalf("%d: not sealed", n)
		}
		if int64(len(c)) != SealedSize(int64(n)) {
			t.Fatalf("%d: sealed %d bytes, SealedSize %d", n, len(c), SealedSize(int64(n)))
		}
		if got, err := PlainSize(int64(len(c))); err != nil || got != int64(n) {
			t.Fatalf("%d: PlainSize %d, %v", n, got, err)
		}
		got, err := openBytes(c, key, "acme/a")
		if err != nil || !bytes.Equal(got, p) {
			t.Fatalf("%d: open: %v (equal %t)", n, err, bytes.Equal(got, p))
		}
	}
}

func TestPlainSizeRefusesImpossibleSizes(t *testing.T) {
	for _, n := range []int64{0, 10, int64(HeaderLen), int64(HeaderLen) + 15, SealedSize(ChunkSize) + 5} {
		if _, err := PlainSize(n); err == nil {
			t.Errorf("PlainSize(%d): no error", n)
		}
	}
}

func TestTamperDetection(t *testing.T) {
	key := testKey()
	p := make([]byte, 2*ChunkSize+100)
	rand.Read(p)
	c := sealBytes(t, p, key, "acme/a")
	full := ChunkSize + tagLen
	cases := map[string][]byte{}
	for _, i := range []int{len(magic) + 1 + IDLen, HeaderLen, HeaderLen + 10, HeaderLen + full - 1, HeaderLen + full + 5, len(c) - 1} {
		d := bytes.Clone(c)
		d[i] ^= 1
		cases["flip "+string(rune('0'+i%10))+"@"+itoa(i)] = d
	}
	cases["cut at a chunk boundary"] = bytes.Clone(c[:HeaderLen+2*full])
	cases["cut in a chunk"] = bytes.Clone(c[:len(c)-3])
	cases["cut after the header"] = bytes.Clone(c[:HeaderLen])
	cases["appended"] = append(bytes.Clone(c), 0)
	cases["appended a copy of the last chunk"] = append(bytes.Clone(c), c[HeaderLen+2*full:]...)
	swapped := bytes.Clone(c)
	copy(swapped[HeaderLen:], c[HeaderLen+full:HeaderLen+2*full])
	copy(swapped[HeaderLen+full:], c[HeaderLen:HeaderLen+full])
	cases["chunks swapped"] = swapped
	dropped := append(bytes.Clone(c[:HeaderLen]), c[HeaderLen+full:]...)
	cases["chunk dropped"] = dropped
	for name, d := range cases {
		if _, err := openBytes(d, key, "acme/a"); !errors.Is(err, ErrTampered) {
			t.Errorf("%s: %v, want ErrTampered", name, err)
		}
	}
	if _, err := openBytes(c, key, "acme/b"); !errors.Is(err, ErrTampered) {
		t.Errorf("moved to another key: %v, want ErrTampered", err)
	}
	if _, err := openBytes(c, testKey(), "acme/a"); !errors.Is(err, ErrTampered) {
		t.Errorf("another data key of the same id: %v, want ErrTampered", err)
	}
	bad := bytes.Clone(c)
	bad[len(magic)] = 9
	if _, err := openBytes(bad, key, "acme/a"); !errors.Is(err, ErrFormat) {
		t.Errorf("unknown version: %v, want ErrFormat", err)
	}
}

func itoa(i int) string {
	var b []byte
	for {
		b = append([]byte{byte('0' + i%10)}, b...)
		if i /= 10; i == 0 {
			return string(b)
		}
	}
}

func TestPlainObjectsAreNotSealed(t *testing.T) {
	for _, s := range []string{"", "<", "<?xml version", "%PDF-1.7", "{\"a\":1}", "\x00IC"} {
		if IsSealed([]byte(s)) {
			t.Errorf("%q counts as sealed", s)
		}
	}
}

func TestParseKey(t *testing.T) {
	k := NewKey()
	if b, err := ParseKey(k); err != nil || len(b) != KeyLen {
		t.Fatalf("NewKey %q: %v", k, err)
	}
	if _, err := ParseKey(strings.Repeat("ab", KeyLen)); err != nil {
		t.Errorf("hex: %v", err)
	}
	for _, s := range []string{"", "short", strings.Repeat("A", 40)} {
		if _, err := ParseKey(s); err == nil {
			t.Errorf("%q: no error", s)
		}
	}
}

func openDB(t *testing.T) *store.DB {
	t.Helper()
	db, err := storetest.Open(t, filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestKeysRotationAndStore(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	acme, err := db.CreateTenant(ctx, "acme", "Acme")
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.CreateTenant(ctx, "other", "Other")
	if err != nil {
		t.Fatal(err)
	}
	old, next := testKey(), testKey()
	m1, err := NewMaster(map[string][]byte{"old": old}, "old")
	if err != nil {
		t.Fatal(err)
	}
	fs, err := blob.NewFS(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	k1 := NewKeys(db, m1)
	p := bytes.Repeat([]byte("<Invoice/>"), 10000)
	n, err := k1.Put(ctx, fs, acme.ID, "acme/1/invoice.xml", bytes.NewReader(p), int64(len(p)))
	if err != nil || n != SealedSize(int64(len(p))) {
		t.Fatalf("put: %d, %v", n, err)
	}
	raw, _, _ := fs.Get(ctx, "acme/1/invoice.xml")
	head := make([]byte, 64)
	io.ReadFull(raw, head)
	raw.Close()
	if !IsSealed(head) || bytes.Contains(head, []byte("Invoice")) {
		t.Fatalf("stored in the clear: %q", head)
	}
	read := func(k *Keys, tenantID int64, key string) ([]byte, int64, bool, error) {
		rc, n, sealed, err := Open(ctx, k, fs, tenantID, key)
		if err != nil {
			return nil, n, sealed, err
		}
		defer rc.Close()
		b, err := io.ReadAll(rc)
		return b, n, sealed, err
	}
	if b, n, sealed, err := read(k1, acme.ID, "acme/1/invoice.xml"); err != nil || !sealed || n != int64(len(p)) || !bytes.Equal(b, p) {
		t.Fatalf("open: %d %t %v", n, sealed, err)
	}
	// Another tenant has no such data key.
	if _, _, _, err := read(k1, other.ID, "acme/1/invoice.xml"); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("other tenant: %v", err)
	}
	// Without keys a sealed object does not open; a plain one does.
	if _, _, _, err := read(nil, acme.ID, "acme/1/invoice.xml"); !errors.Is(err, ErrNoKeys) {
		t.Fatalf("no keys: %v", err)
	}
	fs.Put(ctx, "acme/0/invoice.xml", strings.NewReader("<plain/>"), 8)
	if b, n, sealed, err := read(k1, acme.ID, "acme/0/invoice.xml"); err != nil || sealed || n != 8 || string(b) != "<plain/>" {
		t.Fatalf("plain: %q %d %t %v", b, n, sealed, err)
	}

	// Rotation: the data key is rewrapped, the object stays readable
	// with the new master key alone.
	m2, _ := NewMaster(map[string][]byte{"old": old, "new": next}, "new")
	k2 := NewKeys(db, m2)
	if n, err := k2.Rotate(ctx); err != nil || n != 1 {
		t.Fatalf("rotate: %d, %v", n, err)
	}
	if st, _ := k2.Status(ctx); st["new"] != 1 || st["old"] != 0 {
		t.Fatalf("status: %v", st)
	}
	m3, _ := NewMaster(map[string][]byte{"new": next}, "new")
	k3 := NewKeys(db, m3)
	if b, _, _, err := read(k3, acme.ID, "acme/1/invoice.xml"); err != nil || !bytes.Equal(b, p) {
		t.Fatalf("after rotation: %v", err)
	}
	// Without the master key that wraps it, the data key does not
	// unwrap.
	if _, _, _, err := read(NewKeys(db, m1), acme.ID, "acme/1/invoice.xml"); err == nil {
		t.Fatal("opened with a master key that no longer wraps the data key")
	}
	// A new data key: new objects use it, old ones keep theirs.
	oldID, _, _ := k3.Current(ctx, acme.ID)
	if err := k3.NewDataKeys(ctx, []int64{acme.ID}); err != nil {
		t.Fatal(err)
	}
	newID, _, _ := k3.Current(ctx, acme.ID)
	if newID == oldID {
		t.Fatal("no new data key")
	}
	if b, _, _, err := read(k3, acme.ID, "acme/1/invoice.xml"); err != nil || !bytes.Equal(b, p) {
		t.Fatalf("old object after a new data key: %v", err)
	}
	// A wrapped key moved to another tenant's row does not unwrap.
	dk, _ := db.DataKey(ctx, acme.ID, oldID)
	moved := &store.DataKey{ID: "fedcba9876543210", TenantID: other.ID, MasterID: dk.MasterID, Wrapped: dk.Wrapped}
	if err := db.CreateDataKey(ctx, moved); err != nil {
		t.Fatal(err)
	}
	if _, err := k3.Key(ctx, other.ID, moved.ID); !errors.Is(err, ErrTampered) {
		t.Fatalf("moved wrapped key: %v", err)
	}
}

func TestNewMaster(t *testing.T) {
	if _, err := NewMaster(map[string][]byte{"a": testKey()}, "b"); err == nil {
		t.Error("active not configured: no error")
	}
	if _, err := NewMaster(map[string][]byte{"a b": testKey()}, "a b"); err == nil {
		t.Error("bad id: no error")
	}
	if _, err := NewMaster(map[string][]byte{"a": make([]byte, 16)}, "a"); err == nil {
		t.Error("short key: no error")
	}
}
